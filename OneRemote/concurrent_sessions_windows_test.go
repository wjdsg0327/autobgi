package OneRemote

import (
	"testing"
)

func TestEvaluateConcurrentRDPHostRejectsNativeWindowsClient(t *testing.T) {
	status := evaluateConcurrentRDPHost(concurrentRDPHostInfo{
		ProductName:       "Windows 10 Pro",
		EditionID:         "Professional",
		InstallationType:  "Client",
		ServiceDLL:        `%SystemRoot%\System32\termsrv.dll`,
		ListenerAvailable: true,
	})
	if status.Supported || status.Provider != "native-client" {
		t.Fatalf("status = %+v, want unsupported native client", status)
	}
}

func TestEvaluateConcurrentRDPHostAllowsWindowsServer(t *testing.T) {
	status := evaluateConcurrentRDPHost(concurrentRDPHostInfo{
		ProductName:      "Windows Server 2025 Standard",
		EditionID:        "ServerStandard",
		InstallationType: "Server",
		ServiceDLL:       `%SystemRoot%\System32\termsrv.dll`,
	})
	if !status.Supported || status.Provider != "windows-server" {
		t.Fatalf("status = %+v, want Windows Server support", status)
	}
}

func TestEvaluateConcurrentRDPHostAllowsEnterpriseMultiSession(t *testing.T) {
	status := evaluateConcurrentRDPHost(concurrentRDPHostInfo{
		ProductName:      "Windows 11 Enterprise multi-session",
		EditionID:        "ServerRdsh",
		InstallationType: "Client",
		ServiceDLL:       `%SystemRoot%\System32\termsrv.dll`,
	})
	if !status.Supported || status.Provider != "enterprise-multi-session" {
		t.Fatalf("status = %+v, want Enterprise Multi-Session support", status)
	}
}

func TestEvaluateConcurrentRDPHostRequiresExternalServiceToBeListening(t *testing.T) {
	info := concurrentRDPHostInfo{
		ProductName:      "Windows 10 Pro",
		EditionID:        "Professional",
		InstallationType: "Client",
		ServiceDLL:       `C:\Program Files\RDP Wrapper\rdpwrap.dll`,
	}
	if status := evaluateConcurrentRDPHost(info); status.Supported {
		t.Fatalf("status = %+v, want stopped external service to be rejected", status)
	}
	info.ListenerAvailable = true
	if status := evaluateConcurrentRDPHost(info); !status.Supported || status.Provider != "external-termservice" {
		t.Fatalf("status = %+v, want listening external service support", status)
	}
}
