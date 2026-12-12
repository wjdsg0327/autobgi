package OneRemote

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

type fakeFirewallRunner struct {
	output  []byte
	err     error
	scripts []string
}

func (r *fakeFirewallRunner) Run(script string) ([]byte, error) {
	r.scripts = append(r.scripts, script)
	return r.output, r.err
}

func TestNormalizeAllowedRemoteAddresses(t *testing.T) {
	got, err := normalizeAllowedRemoteAddresses([]string{
		" 192.168.1.5 ", "192.168.1.0/24", "2001:0db8::1", "192.168.1.5",
	})
	if err != nil {
		t.Fatalf("normalizeAllowedRemoteAddresses() error = %v", err)
	}
	want := []string{"192.168.1.0/24", "192.168.1.5", "2001:db8::1"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("addresses = %v, want %v", got, want)
	}
}

func TestNormalizeAllowedRemoteAddressesRejectsBroadOrNamedScopes(t *testing.T) {
	for _, value := range []string{"Any", "LocalSubnet", "0.0.0.0", "::", "0.0.0.0/0", "::/0", "host.example"} {
		t.Run(value, func(t *testing.T) {
			if _, err := normalizeAllowedRemoteAddresses([]string{value}); !errors.Is(err, ErrFirewallUnsafe) {
				t.Fatalf("error = %v, want ErrFirewallUnsafe", err)
			}
		})
	}
}

func TestFirewallEnsureUsesLoopbackAllowlistAndSnapshot(t *testing.T) {
	runner := &fakeFirewallRunner{output: []byte(`{"compliant":true,"error":""}`)}
	controller := newFirewallController(runner, `C:\Temp\ABGI\snapshot.json`)
	if err := controller.Ensure(3389, []string{"10.0.0.0/24"}); err != nil {
		t.Fatalf("Ensure() error = %v", err)
	}
	if len(runner.scripts) != 1 {
		t.Fatalf("runner calls = %d, want 1", len(runner.scripts))
	}
	script := runner.scripts[0]
	for _, expected := range []string{"127.0.0.1", "10.0.0.0/24", "Test-Path -LiteralPath $snapshotPath", "Set-NetFirewallRule", "New-NetFirewallRule"} {
		if !strings.Contains(script, expected) {
			t.Fatalf("firewall script does not contain %q", expected)
		}
	}
	if strings.Contains(script, "::1") {
		t.Fatal("firewall script passes the IPv6 loopback address rejected by NetSecurity")
	}
	if !strings.Contains(script, `C:\Temp\ABGI\snapshot_3389.json`) {
		t.Fatal("firewall script does not use a per-port original-rule snapshot")
	}
	status := controller.LastStatus()
	if !status.Compliant || len(status.AllowedRemoteAddresses) != 2 {
		t.Fatalf("status = %+v", status)
	}
}

func TestFirewallEnsureDropsIPv6LoopbackAddress(t *testing.T) {
	runner := &fakeFirewallRunner{output: []byte(`{"compliant":true,"error":""}`)}
	controller := newFirewallController(runner, `C:\Temp\ABGI\snapshot.json`)
	if err := controller.Ensure(3389, []string{"::1", "::1/128"}); err != nil {
		t.Fatalf("Ensure() error = %v", err)
	}
	if script := runner.scripts[0]; strings.Contains(script, "::1") {
		t.Fatalf("firewall script contains rejected IPv6 loopback address: %s", script)
	}
	if got := controller.LastStatus().AllowedRemoteAddresses; !reflect.DeepEqual(got, []string{"127.0.0.1"}) {
		t.Fatalf("allowed addresses = %v, want IPv4 loopback only", got)
	}
}

func TestSessionManagerFirewallFailurePreventsClientAndReleasesReservation(t *testing.T) {
	factory := &fakeClientFactory{}
	manager, profileID := newTestManager(t, factory)
	manager.ensureFirewall = func() error { return ErrFirewallUnsafe }
	if err := manager.StartProfile(profileID); !errors.Is(err, ErrFirewallUnsafe) {
		t.Fatalf("StartProfile() error = %v, want ErrFirewallUnsafe", err)
	}
	if factory.count() != 0 {
		t.Fatalf("client factory count = %d, want 0", factory.count())
	}
	resources := manager.ResourceStatus()
	if resources.ActiveSessions != 0 || resources.ReservedBytes != 0 {
		t.Fatalf("resources after failure = %+v", resources)
	}
	if _, err := manager.Desktop(profileID); !errors.Is(err, ErrDesktopUnavailable) {
		t.Fatalf("Desktop() error = %v, want ErrDesktopUnavailable", err)
	}
}

func TestConfiguredFirewallStatusIsInformationalOnly(t *testing.T) {
	status := configuredFirewallStatus()
	if status.Enforced {
		t.Fatalf("configured firewall status = %+v, want informational-only status", status)
	}
}

func TestFirewallPowerShellScriptParses(t *testing.T) {
	script := buildFirewallScript("ensure", 3389, []string{"127.0.0.1", "10.0.0.0/24"}, `C:\Temp\ABGI\snapshot_3389.json`)
	encoded := base64.StdEncoding.EncodeToString([]byte(script))
	command := exec.Command(
		"powershell.exe", "-NoProfile", "-NonInteractive", "-Command",
		`$source = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String($env:ABGI_FIREWALL_SCRIPT)); $tokens = $null; $parseErrors = $null; [System.Management.Automation.Language.Parser]::ParseInput($source, [ref]$tokens, [ref]$parseErrors) | Out-Null; if ($parseErrors.Count -gt 0) { $parseErrors | ForEach-Object { Write-Error $_.Message }; exit 1 }`,
	)
	command.Env = append(os.Environ(), "ABGI_FIREWALL_SCRIPT="+encoded)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("PowerShell script parse error: %v\n%s", err, output)
	}
}

func TestFirewallScriptBulkLoadsRuleFilters(t *testing.T) {
	script := buildFirewallScript("check", 3389, []string{"127.0.0.1"}, `C:\Temp\ABGI\snapshot_3389.json`)
	for _, expected := range []string{
		"Get-NetFirewallApplicationFilter -PolicyStore ActiveStore",
		"Get-NetFirewallServiceFilter -PolicyStore ActiveStore",
		"Get-NetFirewallPortFilter -PolicyStore ActiveStore",
		"$applicationByID[[string]$filter.InstanceID]",
		"$portByID[[string]$filter.InstanceID]",
	} {
		if !strings.Contains(script, expected) {
			t.Fatalf("firewall script does not bulk-load filters: missing %q", expected)
		}
	}
}

func TestPowerShellFirewallRunnerKeepsProgressStreamOutOfJSON(t *testing.T) {
	output, err := (powershellFirewallRunner{}).Run(`
[Console]::Error.WriteLine('#< CLIXML progress')
[pscustomobject]@{ compliant = $true; error = '' } | ConvertTo-Json -Compress
`)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if strings.Contains(string(output), "CLIXML") {
		t.Fatalf("stdout contains PowerShell progress stream: %q", output)
	}
	controller := newFirewallController(&fakeFirewallRunner{output: output}, `C:\Temp\ABGI\snapshot.json`)
	if err := controller.Ensure(3389, nil); err != nil {
		t.Fatalf("JSON output was not parseable: %v; output=%q", err, output)
	}
}

func TestPowerShellFirewallRunnerReturnsPureJSONWithNetSecurityProgress(t *testing.T) {
	output, err := (powershellFirewallRunner{}).Run(`
$ErrorActionPreference = 'Stop'
$null = @(Get-NetFirewallRule -PolicyStore ActiveStore -Direction Inbound -Action Allow -Enabled True -ErrorAction Stop)
[pscustomobject]@{ compliant = $true; error = '' } | ConvertTo-Json -Compress
`)
	if err != nil {
		t.Fatalf("read-only NetSecurity query error = %v: %s", err, output)
	}
	var result struct {
		Compliant bool `json:"compliant"`
	}
	if err := json.Unmarshal(output, &result); err != nil {
		t.Fatalf("NetSecurity stdout is not pure JSON: %v; output=%q", err, output)
	}
	if !result.Compliant {
		t.Fatalf("unexpected JSON result: %q", output)
	}
}

func TestLiveFirewallCheckCompletesWithinStartBudget(t *testing.T) {
	if os.Getenv("ABGI_LIVE_FIREWALL_TEST") != "1" {
		t.Skip("set ABGI_LIVE_FIREWALL_TEST=1 to run the read-only Windows Firewall integration test")
	}
	controller := newFirewallController(powershellFirewallRunner{}, filepath.Join(t.TempDir(), "snapshot.json"))
	started := time.Now()
	status := controller.Check(embeddedRDPPort, nil)
	elapsed := time.Since(started)
	if elapsed > 10*time.Second {
		t.Fatalf("firewall check took %s, want at most 10s", elapsed)
	}
	if !status.Compliant {
		t.Fatalf("firewall status is not compliant: %+v", status)
	}
	t.Logf("live firewall check completed in %s", elapsed)
}

func TestFirewallCheckIgnoresRulesScopedToUnrelatedPrograms(t *testing.T) {
	mocks := `
$script:ABGIRules = @(
  [pscustomobject]@{
    Name = 'xray-rule'; InstanceID = 'xray-rule'; DisplayName = 'xray'; Profile = 'Public'; Enabled = 'True'; Direction = 'Inbound'; Action = 'Allow'
    PortFilters = @([pscustomobject]@{ Protocol = 'TCP'; LocalPort = 'Any' })
    ApplicationFilters = @([pscustomobject]@{ Program = 'C:\tools\xray.exe' })
    ServiceFilters = @([pscustomobject]@{ Service = 'Any' })
    AddressFilters = @([pscustomobject]@{ RemoteAddress = @('Any') })
  },
  [pscustomobject]@{
    Name = 'wifi-system-rule'; InstanceID = 'wifi-system-rule'; DisplayName = 'WiFi Direct'; Profile = 'Any'; Enabled = 'True'; Direction = 'Inbound'; Action = 'Allow'
    PortFilters = @([pscustomobject]@{ Protocol = 'TCP'; LocalPort = 'Any' })
    ApplicationFilters = @([pscustomobject]@{ Program = 'System' })
    ServiceFilters = @([pscustomobject]@{ Service = 'Any' })
    AddressFilters = @([pscustomobject]@{ RemoteAddress = @('Any') })
  },
  [pscustomobject]@{
    Name = 'rdp-tcp'; InstanceID = 'rdp-tcp'; DisplayName = 'Remote Desktop TCP'; Profile = 'Any'; Enabled = 'True'; Direction = 'Inbound'; Action = 'Allow'
    PortFilters = @([pscustomobject]@{ Protocol = 'TCP'; LocalPort = '3389' })
    ApplicationFilters = @([pscustomobject]@{ Program = 'Any' })
    ServiceFilters = @([pscustomobject]@{ Service = 'Any' })
    AddressFilters = @([pscustomobject]@{ RemoteAddress = @('127.0.0.1') })
  },
  [pscustomobject]@{
    Name = 'rdp-udp'; InstanceID = 'rdp-udp'; DisplayName = 'Remote Desktop UDP'; Profile = 'Any'; Enabled = 'True'; Direction = 'Inbound'; Action = 'Allow'
    PortFilters = @([pscustomobject]@{ Protocol = 'UDP'; LocalPort = '3389' })
    ApplicationFilters = @([pscustomobject]@{ Program = 'Any' })
    ServiceFilters = @([pscustomobject]@{ Service = 'TermService' })
    AddressFilters = @([pscustomobject]@{ RemoteAddress = @('127.0.0.1') })
  }
)
function Get-NetFirewallRule {
  [CmdletBinding()] param($PolicyStore, $Direction, $Action, $Enabled)
  return $script:ABGIRules
}
function Get-NetFirewallPortFilter {
  [CmdletBinding()] param($PolicyStore, [Parameter(ValueFromPipeline = $true)]$InputObject)
  process {
    if ($null -ne $InputObject) { return $InputObject.PortFilters }
    return @($script:ABGIRules | ForEach-Object {
      $rule = $_
      @($rule.PortFilters | ForEach-Object { [pscustomobject]@{ InstanceID = $rule.InstanceID; Protocol = $_.Protocol; LocalPort = $_.LocalPort } })
    })
  }
}
function Get-NetFirewallApplicationFilter {
  [CmdletBinding()] param($PolicyStore, [Parameter(ValueFromPipeline = $true)]$InputObject)
  process {
    if ($null -ne $InputObject) { return $InputObject.ApplicationFilters }
    return @($script:ABGIRules | ForEach-Object {
      $rule = $_
      @($rule.ApplicationFilters | ForEach-Object { [pscustomobject]@{ InstanceID = $rule.InstanceID; Program = $_.Program } })
    })
  }
}
function Get-NetFirewallServiceFilter {
  [CmdletBinding()] param($PolicyStore, [Parameter(ValueFromPipeline = $true)]$InputObject)
  process {
    if ($null -ne $InputObject) { return $InputObject.ServiceFilters }
    return @($script:ABGIRules | ForEach-Object {
      $rule = $_
      @($rule.ServiceFilters | ForEach-Object { [pscustomobject]@{ InstanceID = $rule.InstanceID; Service = $_.Service } })
    })
  }
}
function Get-NetFirewallAddressFilter {
  [CmdletBinding()] param([Parameter(ValueFromPipeline = $true)]$InputObject)
  process { return $InputObject.AddressFilters }
}
`
	script := mocks + buildFirewallScript("check", 3389, []string{"127.0.0.1"}, `C:\Temp\ABGI\snapshot_3389.json`)
	output, err := (powershellFirewallRunner{}).Run(script)
	if err != nil {
		t.Fatalf("mock firewall check error = %v: %s", err, output)
	}
	var result struct {
		Compliant bool   `json:"compliant"`
		Error     string `json:"error"`
	}
	if err := json.Unmarshal(output, &result); err != nil {
		t.Fatalf("mock firewall output is not JSON: %v; output=%q", err, output)
	}
	if !result.Compliant {
		t.Fatalf("an unrelated program-scoped rule was treated as an RDP rule: %s", result.Error)
	}
}
