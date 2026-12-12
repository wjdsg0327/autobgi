package OneRemote

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf16"

	"auto-bgi/config"
)

var ErrFirewallUnsafe = errors.New("RDP 防火墙不安全")

type FirewallStatus struct {
	Enforced               bool       `json:"enforced"`
	Compliant              bool       `json:"compliant"`
	AllowedRemoteAddresses []string   `json:"allowedRemoteAddresses"`
	Error                  string     `json:"error,omitempty"`
	CheckedAt              *time.Time `json:"checkedAt,omitempty"`
}

type firewallCommandRunner interface {
	Run(script string) ([]byte, error)
}

type powershellFirewallRunner struct{}

func (powershellFirewallRunner) Run(script string) ([]byte, error) {
	encoded := encodePowerShell(script)
	command := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-EncodedCommand", encoded)
	command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	output, err := command.Output()
	if err != nil {
		var exitError *exec.ExitError
		if errors.As(err, &exitError) && len(exitError.Stderr) > 0 {
			return exitError.Stderr, err
		}
	}
	return output, err
}

type firewallController struct {
	mu           sync.Mutex
	runner       firewallCommandRunner
	snapshotPath string
	last         FirewallStatus
}

func newFirewallController(runner firewallCommandRunner, snapshotPath string) *firewallController {
	return &firewallController{runner: runner, snapshotPath: snapshotPath}
}

func defaultFirewallSnapshotPath() string {
	base := strings.TrimSpace(os.Getenv("LOCALAPPDATA"))
	if base == "" {
		base = "."
	}
	return filepath.Join(base, "ABGI", "rdp_firewall_snapshot.json")
}

func normalizeAllowedRemoteAddresses(addresses []string) ([]string, error) {
	seen := make(map[string]struct{}, len(addresses))
	normalized := make([]string, 0, len(addresses))
	for _, raw := range addresses {
		value := strings.TrimSpace(raw)
		if value == "" {
			continue
		}
		if strings.EqualFold(value, "Any") || strings.EqualFold(value, "LocalSubnet") {
			return nil, fmt.Errorf("%w: 不允许地址 %q", ErrFirewallUnsafe, value)
		}

		var canonical string
		if prefix, err := netip.ParsePrefix(value); err == nil {
			prefix = prefix.Masked()
			if prefix.Bits() == 0 {
				return nil, fmt.Errorf("%w: 不允许全网段 %q", ErrFirewallUnsafe, value)
			}
			canonical = prefix.String()
		} else if address, err := netip.ParseAddr(value); err == nil {
			address = address.Unmap()
			if address.IsUnspecified() {
				return nil, fmt.Errorf("%w: 不允许未指定地址 %q", ErrFirewallUnsafe, value)
			}
			canonical = address.String()
		} else {
			return nil, fmt.Errorf("%w: 无效的 IP 或 CIDR %q", ErrFirewallUnsafe, value)
		}
		if _, exists := seen[canonical]; exists {
			continue
		}
		seen[canonical] = struct{}{}
		normalized = append(normalized, canonical)
	}
	sort.Strings(normalized)
	return normalized, nil
}

func effectiveFirewallAddresses(addresses []string) ([]string, error) {
	normalized, err := normalizeAllowedRemoteAddresses(addresses)
	if err != nil {
		return nil, err
	}
	all := append([]string{"127.0.0.1"}, normalized...)
	seen := make(map[string]struct{}, len(all))
	result := make([]string, 0, len(all))
	for _, value := range all {
		if value == "::1" || value == "::1/128" {
			continue
		}
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result, nil
}

func (c *firewallController) Ensure(port int, addresses []string) error {
	status, err := c.run("ensure", port, addresses)
	if err != nil {
		return err
	}
	if !status.Compliant {
		return fmt.Errorf("%w: %s", ErrFirewallUnsafe, status.Error)
	}
	return nil
}

func (c *firewallController) Check(port int, addresses []string) FirewallStatus {
	status, _ := c.run("check", port, addresses)
	return status
}

func (c *firewallController) LastStatus() FirewallStatus {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.last
}

func (c *firewallController) run(action string, port int, addresses []string) (FirewallStatus, error) {
	allowed, err := effectiveFirewallAddresses(addresses)
	if err != nil {
		status := FirewallStatus{AllowedRemoteAddresses: []string{"127.0.0.1"}, Error: err.Error()}
		c.storeStatus(status)
		return status, err
	}
	if port <= 0 || port > 65535 {
		err = fmt.Errorf("%w: RDP 端口无效: %d", ErrFirewallUnsafe, port)
		status := FirewallStatus{AllowedRemoteAddresses: allowed, Error: err.Error()}
		c.storeStatus(status)
		return status, err
	}

	output, runErr := c.runner.Run(buildFirewallScript(action, port, allowed, firewallSnapshotPathForPort(c.snapshotPath, port)))
	if runErr != nil {
		message := strings.TrimSpace(string(output))
		if message == "" {
			message = runErr.Error()
		}
		err = fmt.Errorf("%w: %s", ErrFirewallUnsafe, message)
		status := FirewallStatus{AllowedRemoteAddresses: allowed, Error: err.Error()}
		c.storeStatus(status)
		return status, err
	}

	var result struct {
		Compliant bool   `json:"compliant"`
		Error     string `json:"error"`
	}
	cleaned := bytes.TrimSpace(bytes.TrimPrefix(output, []byte{0xef, 0xbb, 0xbf}))
	if err := json.Unmarshal(cleaned, &result); err != nil {
		err = fmt.Errorf("%w: 无法验证防火墙结果: %v", ErrFirewallUnsafe, err)
		status := FirewallStatus{AllowedRemoteAddresses: allowed, Error: err.Error()}
		c.storeStatus(status)
		return status, err
	}
	now := time.Now()
	status := FirewallStatus{
		Compliant: result.Compliant, AllowedRemoteAddresses: allowed,
		Error: strings.TrimSpace(result.Error), CheckedAt: &now,
	}
	if !status.Compliant && status.Error == "" {
		status.Error = "存在未收紧的 RDP 入站允许规则"
	}
	c.storeStatus(status)
	if !status.Compliant {
		return status, fmt.Errorf("%w: %s", ErrFirewallUnsafe, status.Error)
	}
	return status, nil
}

func (c *firewallController) storeStatus(status FirewallStatus) {
	c.mu.Lock()
	c.last = status
	c.mu.Unlock()
}

func firewallSnapshotPathForPort(path string, port int) string {
	extension := filepath.Ext(path)
	base := strings.TrimSuffix(path, extension)
	return fmt.Sprintf("%s_%d%s", base, port, extension)
}

func buildFirewallScript(action string, port int, allowed []string, snapshotPath string) string {
	quotedAddresses := make([]string, 0, len(allowed))
	for _, address := range allowed {
		quotedAddresses = append(quotedAddresses, psSingleQuote(address))
	}
	return fmt.Sprintf(`
$ErrorActionPreference = 'Stop'
$OutputEncoding = [Text.UTF8Encoding]::new()
[Console]::OutputEncoding = [Text.UTF8Encoding]::new()
$action = %s
$port = %d
$allowed = @(%s)
$snapshotPath = %s

function Test-ABGIPortValue($value, [int]$targetPort) {
  foreach ($entryValue in @($value)) {
    foreach ($entry in ([string]$entryValue -split ',')) {
      $entry = $entry.Trim()
      if ($entry -eq 'Any') { return $true }
      if ($entry -match '^(\d+)-(\d+)$') {
        if ($targetPort -ge [int]$Matches[1] -and $targetPort -le [int]$Matches[2]) { return $true }
      } elseif ($entry -match '^\d+$' -and [int]$entry -eq $targetPort) {
        return $true
      }
    }
  }
  return $false
}

function Test-ABGIRuleAppliesToRDP($applicationFilters, $serviceFilters) {
  $svchostPath = [IO.Path]::GetFullPath((Join-Path $env:SystemRoot 'System32\svchost.exe'))

  $programMatches = ($applicationFilters.Count -eq 0)
  foreach ($filter in $applicationFilters) {
    $program = [string]$filter.Program
    $expandedProgram = [Environment]::ExpandEnvironmentVariables($program)
    if ($program -eq 'Any' -or $expandedProgram -eq $svchostPath) {
      $programMatches = $true
      break
    }
  }

  $serviceMatches = ($serviceFilters.Count -eq 0)
  foreach ($filter in $serviceFilters) {
    $service = [string]$filter.Service
    if ($service -eq 'Any' -or $service -eq 'TermService') {
      $serviceMatches = $true
      break
    }
  }
  return ($programMatches -and $serviceMatches)
}

function Get-ABGIMatchingRules([int]$targetPort) {
  $unique = @{}
  $rules = @(Get-NetFirewallRule -PolicyStore ActiveStore -Direction Inbound -Action Allow -Enabled True -ErrorAction Stop)
  $applicationByID = @{}
  foreach ($filter in @(Get-NetFirewallApplicationFilter -PolicyStore ActiveStore -ErrorAction Stop)) {
    $applicationByID[[string]$filter.InstanceID] = $filter
  }
  $serviceByID = @{}
  foreach ($filter in @(Get-NetFirewallServiceFilter -PolicyStore ActiveStore -ErrorAction Stop)) {
    $serviceByID[[string]$filter.InstanceID] = $filter
  }
  $portByID = @{}
  foreach ($filter in @(Get-NetFirewallPortFilter -PolicyStore ActiveStore -ErrorAction Stop)) {
    $portByID[[string]$filter.InstanceID] = $filter
  }
  foreach ($rule in $rules) {
    $instanceID = [string]$rule.InstanceID
    $applicationFilters = $(if ($applicationByID.ContainsKey($instanceID)) { @($applicationByID[$instanceID]) } else { @() })
    $serviceFilters = $(if ($serviceByID.ContainsKey($instanceID)) { @($serviceByID[$instanceID]) } else { @() })
    if (-not (Test-ABGIRuleAppliesToRDP $applicationFilters $serviceFilters)) { continue }
    $portFilters = $(if ($portByID.ContainsKey($instanceID)) { @($portByID[$instanceID]) } else { @() })
    foreach ($filter in $portFilters) {
      $protocol = [string]$filter.Protocol
      if (($protocol -eq 'TCP' -or $protocol -eq '6' -or $protocol -eq 'UDP' -or $protocol -eq '17') -and (Test-ABGIPortValue $filter.LocalPort $targetPort)) {
        $unique[$rule.Name] = $rule
      }
    }
  }
  return @($unique.Values)
}

function Get-ABGIProtocol($rule) {
  foreach ($filter in @($rule | Get-NetFirewallPortFilter -ErrorAction Stop)) {
    $protocol = [string]$filter.Protocol
    if ($protocol -eq 'TCP' -or $protocol -eq '6') { return 'TCP' }
    if ($protocol -eq 'UDP' -or $protocol -eq '17') { return 'UDP' }
  }
  return ''
}

function Test-ABGIExactRulePort($rule, [int]$targetPort) {
  $matched = $false
  foreach ($filter in @($rule | Get-NetFirewallPortFilter -ErrorAction Stop)) {
    $protocol = [string]$filter.Protocol
    if ($protocol -ne 'TCP' -and $protocol -ne '6' -and $protocol -ne 'UDP' -and $protocol -ne '17') { continue }
    foreach ($entryValue in @($filter.LocalPort)) {
      foreach ($entry in ([string]$entryValue -split ',')) {
        $entry = $entry.Trim()
        if (Test-ABGIPortValue $entry $targetPort) {
          if ($entry -notmatch '^\d+$' -or [int]$entry -ne $targetPort) { return $false }
          $matched = $true
        }
      }
    }
  }
  return $matched
}

function Test-ABGIAddresses($rule, [string[]]$expected) {
  $actual = @($rule | Get-NetFirewallAddressFilter -ErrorAction Stop | ForEach-Object { @($_.RemoteAddress) }) | ForEach-Object { [string]$_ } | Sort-Object -Unique
  $wanted = @($expected) | Sort-Object -Unique
  if ($actual.Count -ne $wanted.Count) { return $false }
  return (@(Compare-Object -ReferenceObject $wanted -DifferenceObject $actual).Count -eq 0)
}

try {
  if ($action -eq 'ensure') {
    $identity = [Security.Principal.WindowsIdentity]::GetCurrent()
    $principal = New-Object Security.Principal.WindowsPrincipal($identity)
    if (-not $principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
      throw 'ABGI 必须以管理员权限运行才能保护 RDP 防火墙'
    }

    $rules = @(Get-ABGIMatchingRules $port)
    if (-not (Test-Path -LiteralPath $snapshotPath)) {
      $directory = Split-Path -Parent $snapshotPath
      if ($directory) { New-Item -ItemType Directory -Path $directory -Force | Out-Null }
      $snapshot = @($rules | ForEach-Object {
        $rule = $_
        $portFilters = @($rule | Get-NetFirewallPortFilter)
        $addressFilters = @($rule | Get-NetFirewallAddressFilter)
        $applicationFilters = @($rule | Get-NetFirewallApplicationFilter)
        $serviceFilters = @($rule | Get-NetFirewallServiceFilter)
        [pscustomobject]@{
          Name = $rule.Name; DisplayName = $rule.DisplayName; Profile = [string]$rule.Profile
          Enabled = [string]$rule.Enabled; Direction = [string]$rule.Direction; Action = [string]$rule.Action
          Protocol = @($portFilters | ForEach-Object { [string]$_.Protocol })
          LocalPort = @($portFilters | ForEach-Object { @($_.LocalPort) })
          RemoteAddress = @($addressFilters | ForEach-Object { @($_.RemoteAddress) })
          Program = @($applicationFilters | ForEach-Object { [string]$_.Program })
          Service = @($serviceFilters | ForEach-Object { [string]$_.Service })
        }
      })
      [pscustomobject]@{ port = $port; capturedAt = (Get-Date).ToString('o'); rules = $snapshot } |
        ConvertTo-Json -Depth 8 | Set-Content -LiteralPath $snapshotPath -Encoding UTF8
    }

    $hasTCP = $false
    $hasUDP = $false
    foreach ($rule in $rules) {
      $protocol = Get-ABGIProtocol $rule
      if ($protocol -eq 'TCP') { $hasTCP = $true }
      if ($protocol -eq 'UDP') { $hasUDP = $true }
      if (-not (Test-ABGIAddresses $rule $allowed)) {
        if (-not (Test-ABGIExactRulePort $rule $port)) {
          throw ('规则 ' + $rule.DisplayName + ' 同时覆盖其他端口，无法在不影响其他服务的情况下安全收紧')
        }
        Set-NetFirewallRule -Name $rule.Name -RemoteAddress $allowed -ErrorAction Stop | Out-Null
      }
    }
    if (-not $hasTCP) {
      New-NetFirewallRule -Name ('ABGI-RDP-TCP-' + $port) -DisplayName ('ABGI RDP TCP ' + $port) -Direction Inbound -Action Allow -Enabled True -Profile Any -Protocol TCP -LocalPort $port -RemoteAddress $allowed -ErrorAction Stop | Out-Null
    }
    if (-not $hasUDP) {
      New-NetFirewallRule -Name ('ABGI-RDP-UDP-' + $port) -DisplayName ('ABGI RDP UDP ' + $port) -Direction Inbound -Action Allow -Enabled True -Profile Any -Protocol UDP -LocalPort $port -RemoteAddress $allowed -ErrorAction Stop | Out-Null
    }
  }

  $verifiedRules = @(Get-ABGIMatchingRules $port)
  $verifiedTCP = $false
  $verifiedUDP = $false
  $compliant = ($verifiedRules.Count -gt 0)
  foreach ($rule in $verifiedRules) {
    $protocol = Get-ABGIProtocol $rule
    if ($protocol -eq 'TCP') { $verifiedTCP = $true }
    if ($protocol -eq 'UDP') { $verifiedUDP = $true }
    if (-not (Test-ABGIAddresses $rule $allowed)) { $compliant = $false }
  }
  if (-not $verifiedTCP -or -not $verifiedUDP) { $compliant = $false }
  [pscustomobject]@{ compliant = $compliant; error = $(if ($compliant) { '' } else { '存在未收紧、缺失或无法验证的 RDP TCP/UDP 入站允许规则' }) } | ConvertTo-Json -Compress
} catch {
  [pscustomobject]@{ compliant = $false; error = $_.Exception.Message } | ConvertTo-Json -Compress
  exit 0
}
`, psSingleQuote(action), port, strings.Join(quotedAddresses, ","), psSingleQuote(snapshotPath))
}

func psSingleQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "''") + "'"
}

func encodePowerShell(script string) string {
	encoded := utf16.Encode([]rune(script))
	buffer := make([]byte, len(encoded)*2)
	for i, value := range encoded {
		binary.LittleEndian.PutUint16(buffer[i*2:], value)
	}
	return base64.StdEncoding.EncodeToString(buffer)
}

var defaultFirewall = newFirewallController(powershellFirewallRunner{}, defaultFirewallSnapshotPath())

func ensureFirewallForConfig(cfg config.OneRemote) error {
	if strings.ToLower(strings.TrimSpace(cfg.Mode)) != "embedded" {
		return nil
	}
	return defaultFirewall.Ensure(embeddedRDPPort, nil)
}

func configuredFirewallStatus() FirewallStatus {
	return FirewallStatus{Enforced: false}
}
