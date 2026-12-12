param(
    [string]$OutputPath = (Join-Path $PSScriptRoot "catalog.go")
)

$ErrorActionPreference = "Stop"

$sourceURL = "https://wiki.biligame.com/ys/%E9%A3%9F%E7%89%A9%E4%B8%80%E8%A7%88"
$correctionSourceURL = "https://wiki.hoyolab.com/pc/genshin/entry/1898?lang=zh-cn"
$apiURL = "https://wiki.biligame.com/ys/api.php"
$ingredientOverrides = @{
    # HoYoWiki 中白灵蛋卷及其特色料理都记录为 3 个鸟蛋。
    "白灵蛋卷" = "白灵果*3、面粉*3、鸟蛋*3、酸奶油*1"
    # HoYoWiki 中红烧肉圆及四喜圆满都记录为 2 个鸟蛋。
    "四喜圆满" = "兽肉*4、竹笋*2、鸟蛋*2、盐*1"
}
$query = "[[分类:食物]]" +
    "|?食物名称" +
    "|?食物稀有度" +
    "|?食物类别" +
    "|?食物类型" +
    "|?所属国家" +
    "|?实装版本" +
    "|?食物所需食材" +
    "|?食物获取方式" +
    "|limit=500"

$response = Invoke-RestMethod -Method Get -Uri $apiURL -Body @{
    action = "ask"
    query  = $query
    format = "json"
} -TimeoutSec 90

function First-Value($values) {
    return [string]($values | Select-Object -First 1)
}

function Quote-GoString([string]$value) {
    return ConvertTo-Json -InputObject $value -Compress
}

$recipes = foreach ($property in $response.query.results.PSObject.Properties) {
    $printouts = $property.Value.printouts
    $type = First-Value $printouts.'食物类型'
    $rawIngredients = First-Value $printouts.'食物所需食材'
    if ($ingredientOverrides.ContainsKey($property.Name)) {
        $rawIngredients = $ingredientOverrides[$property.Name]
    }

    if (($type -ne "正常料理" -and $type -ne "特殊料理") -or -not $rawIngredients) {
        continue
    }

    $ingredients = foreach ($token in ($rawIngredients -split "、")) {
        if ($token -notmatch "^(.*)\*(\d+)$") {
            throw "无法解析 $($property.Name) 的食材：$token"
        }
        [pscustomobject]@{
            Name   = $Matches[1]
            Amount = [int]$Matches[2]
        }
    }

    $character = ""
    $baseRecipe = ""
    if ($type -eq "特殊料理") {
        $source = First-Value $printouts.'食物获取方式'
        $characterMatch = [regex]::Match(
            $source,
            '【角色】.*?</span>&nbsp;&nbsp;\[\[([^\]|]+)(?:\|[^\]]*)?\]\]',
            [System.Text.RegularExpressions.RegexOptions]::Singleline
        )
        $recipeMatch = [regex]::Match(
            $source,
            '【食谱】.*?</span>&nbsp;&nbsp;\[\[([^\]|]+)(?:\|[^\]]*)?\]\]',
            [System.Text.RegularExpressions.RegexOptions]::Singleline
        )
        if (-not $characterMatch.Success -or -not $recipeMatch.Success) {
            throw "无法解析特殊料理 $($property.Name) 的角色或基础食谱"
        }
        $character = $characterMatch.Groups[1].Value
        $baseRecipe = $recipeMatch.Groups[1].Value
    }

    $rarityText = First-Value $printouts.'食物稀有度'
    [pscustomobject]@{
        Name        = $property.Name
        Rarity      = if ($rarityText) { [int]$rarityText } else { 0 }
        Category    = First-Value $printouts.'食物类别'
        Type        = $type
        Region      = First-Value $printouts.'所属国家'
        Version     = First-Value $printouts.'实装版本'
        Ingredients = @($ingredients)
        BaseRecipe  = $baseRecipe
        Character   = $character
    }
}

# 中文注释：BWiki 数据更新存在延迟，先补入官方 7.2 版本新增的料理，确保生成快照完整。
$manualRecipes = @(
    [pscustomobject]@{
        Name = "基捷鸡"; Rarity = 3; Category = "提升伤害"; Type = "正常料理"; Region = "至冬"; Version = "7.2"
        Ingredients = @(
            [pscustomobject]@{ Name = "禽肉"; Amount = 3 }
            [pscustomobject]@{ Name = "面粉"; Amount = 2 }
            [pscustomobject]@{ Name = "黄油"; Amount = 2 }
            [pscustomobject]@{ Name = "雪球花"; Amount = 1 }
        )
        BaseRecipe = ""; Character = ""
    }
    [pscustomobject]@{
        Name = "鱼子酱布林饼"; Rarity = 3; Category = "提升攻击"; Type = "正常料理"; Region = "至冬"; Version = "7.2"
        Ingredients = @(
            [pscustomobject]@{ Name = "鱼肉"; Amount = 4 }
            [pscustomobject]@{ Name = "面粉"; Amount = 2 }
            [pscustomobject]@{ Name = "鸟蛋"; Amount = 2 }
            [pscustomobject]@{ Name = "酸奶油"; Amount = 1 }
        )
        BaseRecipe = ""; Character = ""
    }
    [pscustomobject]@{
        Name = "酸辣杂拌汤"; Rarity = 3; Category = "恢复体力"; Type = "正常料理"; Region = "至冬"; Version = "7.2"
        Ingredients = @(
            [pscustomobject]@{ Name = "鱼肉"; Amount = 3 }
            [pscustomobject]@{ Name = "卷心菜"; Amount = 3 }
            [pscustomobject]@{ Name = "蘑菇"; Amount = 2 }
            [pscustomobject]@{ Name = "酸奶油"; Amount = 2 }
        )
        BaseRecipe = ""; Character = ""
    }
    [pscustomobject]@{
        Name = "雪色夜曲"; Rarity = 2; Category = "提升暴击"; Type = "正常料理"; Region = "至冬"; Version = "7.2"
        Ingredients = @(
            [pscustomobject]@{ Name = "灯笼莓"; Amount = 1 }
            [pscustomobject]@{ Name = "黑麦"; Amount = 1 }
        )
        BaseRecipe = ""; Character = ""
    }
    [pscustomobject]@{
        Name = "「能量补充餐」"; Rarity = 1; Category = "恢复血量"; Type = "特殊料理"; Region = "至冬"; Version = "7.2"
        Ingredients = @(
            [pscustomobject]@{ Name = "香肠"; Amount = 1 }
            [pscustomobject]@{ Name = "胡椒"; Amount = 1 }
        )
        BaseRecipe = "老庭院熏肠"; Character = "米提亚"
    }
    [pscustomobject]@{
        Name = "「应急防御墙」"; Rarity = 2; Category = "持续恢复"; Type = "特殊料理"; Region = "至冬"; Version = "7.2"
        Ingredients = @(
            [pscustomobject]@{ Name = "黑麦粉"; Amount = 2 }
            [pscustomobject]@{ Name = "盐"; Amount = 1 }
            [pscustomobject]@{ Name = "糖"; Amount = 1 }
        )
        BaseRecipe = "格鲁波夫黑列巴"; Character = "瓦列里"
    }
)
# 中文注释：手工数据优先，过滤接口中可能后来补录的同名料理，避免重跑脚本时产生重复项。
$manualRecipeKeys = @{}
foreach ($manualRecipe in $manualRecipes) {
    $manualRecipeKeys["$($manualRecipe.Type)|$($manualRecipe.Name)"] = $true
}
$recipes = @($recipes | Where-Object {
    -not $manualRecipeKeys.ContainsKey("$($_.Type)|$($_.Name)")
})
$recipes += $manualRecipes
$recipes = @($recipes | Sort-Object @{
    Expression = { if ($_.Type -eq "正常料理") { 0 } else { 1 } }
}, Name)

if ($recipes.Count -eq 0) {
    throw "未查询到料理数据"
}

$normalCount = @($recipes | Where-Object Type -eq "正常料理").Count
$specialCount = @($recipes | Where-Object Type -eq "特殊料理").Count
$builder = [System.Text.StringBuilder]::new()
$tab = "`t"

[void]$builder.AppendLine("// 代码由 generate_cooking_recipes.ps1 生成，请勿手工修改。")
[void]$builder.AppendLine("// 中文说明：本文件由食材一条龙目录脚本生成，手工修改会在下次同步时被覆盖。")
[void]$builder.AppendLine()
[void]$builder.AppendLine("package ingredientflow")
[void]$builder.AppendLine()
[void]$builder.AppendLine('import "strings"')
[void]$builder.AppendLine()
[void]$builder.AppendLine("const (")
[void]$builder.AppendLine("// CookingRecipeSourceURL 是料理目录的主数据来源。")
[void]$builder.AppendLine(($tab + 'CookingRecipeSourceURL = {0}' -f (Quote-GoString $sourceURL)))
[void]$builder.AppendLine("// CookingRecipeCorrectionSourceURL 是料理配方校对来源。")
[void]$builder.AppendLine(($tab + 'CookingRecipeCorrectionSourceURL = {0}' -f (Quote-GoString $correctionSourceURL)))
[void]$builder.AppendLine("// CookingRecipeDataUpdated 是当前料理目录快照日期。")
[void]$builder.AppendLine(($tab + 'CookingRecipeDataUpdated = {0}' -f (Quote-GoString (Get-Date -Format "yyyy-MM-dd"))))
[void]$builder.AppendLine("// CookingRecipeTypeNormal 表示普通料理。")
[void]$builder.AppendLine($tab + 'CookingRecipeTypeNormal = "正常料理"')
[void]$builder.AppendLine("// CookingRecipeTypeSpecial 表示角色特色料理。")
[void]$builder.AppendLine($tab + 'CookingRecipeTypeSpecial = "特殊料理"')
[void]$builder.AppendLine(")")
[void]$builder.AppendLine()
[void]$builder.AppendLine("// CookingIngredient 表示一道料理所需的单项食材及数量。")
[void]$builder.AppendLine("type CookingIngredient struct {")
[void]$builder.AppendLine($tab + 'Name string `json:"name"`')
[void]$builder.AppendLine($tab + 'Amount int `json:"amount"`')
[void]$builder.AppendLine("}")
[void]$builder.AppendLine()
[void]$builder.AppendLine("// CookingRecipe 保存料理名称、分类、来源和原始食材配方。")
[void]$builder.AppendLine("type CookingRecipe struct {")
[void]$builder.AppendLine($tab + 'Name string `json:"name"`')
[void]$builder.AppendLine($tab + 'Rarity int `json:"rarity"`')
[void]$builder.AppendLine($tab + 'Category string `json:"category"`')
[void]$builder.AppendLine($tab + 'Type string `json:"type"`')
[void]$builder.AppendLine($tab + 'Region string `json:"region"`')
[void]$builder.AppendLine($tab + 'Version string `json:"version"`')
[void]$builder.AppendLine($tab + 'Ingredients []CookingIngredient `json:"ingredients"`')
[void]$builder.AppendLine($tab + 'BaseRecipe string `json:"baseRecipe,omitempty"`')
[void]$builder.AppendLine($tab + 'Character string `json:"character,omitempty"`')
[void]$builder.AppendLine("}")
[void]$builder.AppendLine()
[void]$builder.AppendLine("// CookingRecipeList 保存全部普通料理和角色特色料理的目录快照。")
[void]$builder.AppendLine(("// 中文说明：当前快照包含 {0} 道普通料理和 {1} 道特色料理。" -f $normalCount, $specialCount))
[void]$builder.AppendLine("var CookingRecipeList = []CookingRecipe{")

foreach ($recipe in $recipes) {
    $ingredientLiterals = foreach ($ingredient in $recipe.Ingredients) {
        "{{Name: {0}, Amount: {1}}}" -f (Quote-GoString $ingredient.Name), $ingredient.Amount
    }

    $fields = @(
        ("Name: " + (Quote-GoString $recipe.Name))
        ("Rarity: " + $recipe.Rarity)
        ("Category: " + (Quote-GoString $recipe.Category))
        ("Type: " + (Quote-GoString $recipe.Type))
        ("Region: " + (Quote-GoString $recipe.Region))
        ("Version: " + (Quote-GoString $recipe.Version))
        ("Ingredients: []CookingIngredient{" + ($ingredientLiterals -join ", ") + "}")
    )
    if ($recipe.BaseRecipe) {
        $fields += "BaseRecipe: " + (Quote-GoString $recipe.BaseRecipe)
    }
    if ($recipe.Character) {
        $fields += "Character: " + (Quote-GoString $recipe.Character)
    }
    [void]$builder.AppendLine("`t{" + ($fields -join ", ") + "},")
}

[void]$builder.AppendLine("}")
[void]$builder.AppendLine()
[void]$builder.AppendLine("// FindCookingRecipeByName 按完整名称查找料理，避免把相似名称误当成同一配方。")
[void]$builder.AppendLine("func FindCookingRecipeByName(name string) (CookingRecipe, bool) {")
[void]$builder.AppendLine("`tname = strings.TrimSpace(name)")
[void]$builder.AppendLine($tab + 'if name == "" {')
[void]$builder.AppendLine("`t`treturn CookingRecipe{}, false")
[void]$builder.AppendLine("`t}")
[void]$builder.AppendLine("`tfor _, recipe := range CookingRecipeList {")
[void]$builder.AppendLine("`t`tif recipe.Name == name {")
[void]$builder.AppendLine("`t`t`treturn recipe, true")
[void]$builder.AppendLine("`t`t}")
[void]$builder.AppendLine("`t}")
[void]$builder.AppendLine("`treturn CookingRecipe{}, false")
[void]$builder.AppendLine("}")

[System.IO.File]::WriteAllText(
    $OutputPath,
    $builder.ToString(),
    [System.Text.UTF8Encoding]::new($false)
)

Write-Host "已生成 $($recipes.Count) 道料理：普通料理 $normalCount，道特殊料理 $specialCount 道。"


