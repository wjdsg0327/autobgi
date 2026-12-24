[CmdletBinding()]
param(
    # 默认沿用当前 Rust 主机目标，也允许显式指定已安装的 Windows x64 目标。
    [string]$TargetTriple,
    # 只生成构建产物和发布清单，不改动 ABGI 的 bin 目录。
    [switch]$BuildOnly
)

# 所有路径以脚本位置为准，并显式指定 Cargo 输出目录以覆盖外部 target-dir 配置。
$ErrorActionPreference = 'Stop'
$rustRoot = (Resolve-Path -LiteralPath $PSScriptRoot).Path
$repoRoot = (Resolve-Path -LiteralPath (Join-Path $rustRoot '../..')).Path
$targetRoot = Join-Path $rustRoot 'target'
$cargoManifestPath = Join-Path $rustRoot 'Cargo.toml'
$dllName = 'BgiDesktopAvatar.dll'
$releaseManifestName = 'BgiDesktopAvatar.release.json'

# 构建清单先写入同目录临时文件，再原子替换，避免留下半截 JSON。
function Write-AtomicManifest {
    param([string]$Path, [string]$Content)
    $temporaryPath = '{0}.{1}.tmp' -f $Path, [Guid]::NewGuid().ToString('N')
    try {
        [System.IO.File]::WriteAllText($temporaryPath, $Content, [System.Text.UTF8Encoding]::new($false))
        if (Test-Path -LiteralPath $Path -PathType Leaf) {
            # 显式传递 .NET null 字符串，避免 PowerShell 将 $null 转为空路径。
            [System.IO.File]::Replace($temporaryPath, $Path, [NullString]::Value)
        }
        else {
            [System.IO.File]::Move($temporaryPath, $Path)
        }
    }
    finally {
        # 仅移除本次创建的临时文件，不删除既有构建产物。
        if (Test-Path -LiteralPath $temporaryPath -PathType Leaf) {
            Remove-Item -LiteralPath $temporaryPath -Force
        }
    }
}

# 读取编译器主机信息，拒绝意外部署 32 位或非 Windows 产物。
$rustcInfo = @(& rustc -vV)
if ($LASTEXITCODE -ne 0) {
    throw 'rustc 执行失败，请检查 Rust 工具链和 PATH。'
}
$hostLine = $rustcInfo | Where-Object { $_ -match '^host:' } | Select-Object -First 1
if (-not $hostLine) {
    throw 'rustc 未返回 host 目标，无法确定构建架构。'
}
if ([string]::IsNullOrWhiteSpace($TargetTriple)) {
    $TargetTriple = ($hostLine -split ':', 2)[1].Trim()
}
if ($TargetTriple -notmatch '^x86_64-pc-windows-(msvc|gnu)$') {
    throw "只允许 Windows x64 目标，当前目标为 '$TargetTriple'。"
}

# 从 Cargo 元数据读取包版本，避免手工填写的发布版本与 Cargo.toml 脱节。
$metadataOutput = @(& cargo metadata --format-version 1 --no-deps --locked --manifest-path $cargoManifestPath)
if ($LASTEXITCODE -ne 0) {
    throw '读取 Cargo 包元数据失败，已取消构建和部署。'
}
$metadata = ($metadataOutput -join [Environment]::NewLine) | ConvertFrom-Json
$package = @($metadata.packages | Where-Object {
    [System.IO.Path]::GetFullPath($_.manifest_path) -eq $cargoManifestPath
})
if ($package.Count -ne 1 -or $package[0].name -ne 'rust_bgi') {
    throw 'Cargo 元数据未包含当前 rust_bgi 包，已取消构建和部署。'
}

# 固定 Windows x64、Release、锁文件和输出目录，构建失败时完全不进入部署阶段。
& cargo build --release --locked --manifest-path $cargoManifestPath --target $TargetTriple --target-dir $targetRoot
if ($LASTEXITCODE -ne 0) {
    throw "Cargo 构建失败，退出码：$LASTEXITCODE；bin 中的旧文件保持不变。"
}
$artifactDirectory = Join-Path (Join-Path $targetRoot $TargetTriple) 'release'
$sourcePath = Join-Path $artifactDirectory $dllName
$sourceManifestPath = Join-Path $artifactDirectory $releaseManifestName
if (-not (Test-Path -LiteralPath $sourcePath -PathType Leaf)) {
    throw "构建成功但未找到本次目标 DLL：$sourcePath"
}

# 检查 DOS、PE 签名和 Machine，避免仅凭扩展名或文件名信任产物架构。
$sourceBytes = [System.IO.File]::ReadAllBytes($sourcePath)
if ($sourceBytes.Length -lt 0x40 -or $sourceBytes[0] -ne 0x4D -or $sourceBytes[1] -ne 0x5A) {
    throw "DLL 缺少有效的 DOS 头：$sourcePath"
}
$peOffset = [System.BitConverter]::ToInt32($sourceBytes, 0x3C)
if ($peOffset -lt 0x40 -or [long]$peOffset + 6 -gt $sourceBytes.Length) {
    throw "DLL 的 PE 头偏移无效：$sourcePath"
}
$hasPeSignature = $sourceBytes[$peOffset] -eq 0x50 -and
    $sourceBytes[$peOffset + 1] -eq 0x45 -and
    $sourceBytes[$peOffset + 2] -eq 0x00 -and
    $sourceBytes[$peOffset + 3] -eq 0x00
$machine = [System.BitConverter]::ToUInt16($sourceBytes, $peOffset + 4)
if (-not $hasPeSignature -or $machine -ne 0x8664) {
    throw "DLL 不是有效的 Windows x64 PE 文件：$sourcePath"
}

# 生成带版本、目标架构、大小和 SHA-256 的发布清单，构建模式也可直接交付这两个文件。
$sourceHash = (Get-FileHash -LiteralPath $sourcePath -Algorithm SHA256).Hash
$releaseManifest = [ordered]@{
    schemaVersion = 1
    packageName = $package[0].name
    packageVersion = $package[0].version
    targetTriple = $TargetTriple
    profile = 'release'
    fileName = $dllName
    sizeBytes = $sourceBytes.LongLength
    sha256 = $sourceHash
    rustcVersion = $rustcInfo[0]
    createdAtUtc = [DateTime]::UtcNow.ToString('o')
}
Write-AtomicManifest -Path $sourceManifestPath -Content ($releaseManifest | ConvertTo-Json)
Write-Host "[构建] $sourcePath"
Write-Host "[清单] $sourceManifestPath"
Write-Host "[信息] 版本 $($package[0].version)；目标 $TargetTriple；大小 $($sourceBytes.LongLength) 字节；SHA-256 $sourceHash"
if ($BuildOnly) {
    # BuildOnly 在构建目录完成后立即返回，确保不会创建或改动仓库 bin 目录。
    return
}

# DLL 与清单是两个独立文件，逐个原子替换并保留备份；后续失败时尽力回滚而不是声称永不部分更新。
$destinationDirectory = Join-Path $repoRoot 'bin'
New-Item -ItemType Directory -Path $destinationDirectory -Force | Out-Null
$transactionId = [Guid]::NewGuid().ToString('N')
$releaseFiles = @()
foreach ($fileName in @($dllName, $releaseManifestName)) {
    $releaseFiles += [pscustomobject]@{
        Source = Join-Path $artifactDirectory $fileName
        Destination = Join-Path $destinationDirectory $fileName
        Stage = Join-Path $destinationDirectory ('.{0}.{1}.tmp' -f $fileName, $transactionId)
        Backup = Join-Path $destinationDirectory ('.{0}.{1}.backup' -f $fileName, $transactionId)
        HadPrevious = $false
        Committed = $false
        Hash = ''
    }
}
$completed = $false
try {
    # 所有文件先完成复制和哈希校验，再触碰任一正式目标文件。
    foreach ($releaseFile in $releaseFiles) {
        if ((Test-Path -LiteralPath $releaseFile.Destination) -and
            -not (Test-Path -LiteralPath $releaseFile.Destination -PathType Leaf)) {
            throw "部署目标不是普通文件：$($releaseFile.Destination)"
        }
        $releaseFile.HadPrevious = Test-Path -LiteralPath $releaseFile.Destination -PathType Leaf
        Copy-Item -LiteralPath $releaseFile.Source -Destination $releaseFile.Stage -Force
        $releaseFile.Hash = (Get-FileHash -LiteralPath $releaseFile.Source -Algorithm SHA256).Hash
        if ((Get-FileHash -LiteralPath $releaseFile.Stage -Algorithm SHA256).Hash -ne $releaseFile.Hash) {
            throw "临时部署文件哈希不一致：$($releaseFile.Stage)"
        }
    }

    # 备份由同一目录的原子替换操作生成，目标文件被占用时会失败并进入回滚。
    foreach ($releaseFile in $releaseFiles) {
        if ($releaseFile.HadPrevious) {
            [System.IO.File]::Replace($releaseFile.Stage, $releaseFile.Destination, $releaseFile.Backup)
        }
        else {
            [System.IO.File]::Move($releaseFile.Stage, $releaseFile.Destination)
        }
        $releaseFile.Committed = $true
        if ((Get-FileHash -LiteralPath $releaseFile.Destination -Algorithm SHA256).Hash -ne $releaseFile.Hash) {
            throw "部署后哈希校验失败：$($releaseFile.Destination)"
        }
    }
    $completed = $true
}
catch {
    # 逆序恢复已经替换的文件；回滚失败时保留备份路径供人工恢复，并明确报告可能的部分更新。
    $publishError = $_.Exception.Message
    $rollbackErrors = @()
    for ($index = $releaseFiles.Count - 1; $index -ge 0; $index--) {
        $releaseFile = $releaseFiles[$index]
        if (-not $releaseFile.Committed) {
            continue
        }
        try {
            if ($releaseFile.HadPrevious) {
                if (Test-Path -LiteralPath $releaseFile.Destination -PathType Leaf) {
                    [System.IO.File]::Replace($releaseFile.Backup, $releaseFile.Destination, [NullString]::Value)
                }
                else {
                    [System.IO.File]::Move($releaseFile.Backup, $releaseFile.Destination)
                }
            }
            else {
                Remove-Item -LiteralPath $releaseFile.Destination -Force
            }
        }
        catch {
            $rollbackErrors += "$($releaseFile.Destination)：$($_.Exception.Message)；备份：$($releaseFile.Backup)"
        }
    }
    if ($rollbackErrors.Count -gt 0) {
        throw "发布失败：$publishError。回滚也失败，可能存在部分更新，请先检查备份：$($rollbackErrors -join '；')"
    }
    throw "发布失败，已恢复发布前文件状态：$publishError"
}
finally {
    # 只清理本次临时文件；成功后才删除备份，回滚异常时保留仍存在的备份。
    foreach ($releaseFile in $releaseFiles) {
        if (Test-Path -LiteralPath $releaseFile.Stage -PathType Leaf) {
            Remove-Item -LiteralPath $releaseFile.Stage -Force -ErrorAction Continue
        }
        if ($completed -and (Test-Path -LiteralPath $releaseFile.Backup -PathType Leaf)) {
            Remove-Item -LiteralPath $releaseFile.Backup -Force -ErrorAction Continue
        }
    }
}
Write-Host "[完成] DLL 和发布清单已部署到：$destinationDirectory"
Write-Host '[提示] 请重新启动 ABGI，已经加载的 DLL 不会自动切换到新文件。'
