package OneRemote

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"auto-bgi/auth"
	"auto-bgi/config"
	"github.com/gin-gonic/gin"
)

func TestLogoutProfileStopsReconnectBeforeLogoff(t *testing.T) {
	gin.SetMode(gin.TestMode)
	originalConfig := config.Cfg.OneRemote
	originalStore := defaultProfileStore
	originalManager := defaultManager
	originalFind := logoutFindSessionID
	originalForce := logoutForce
	defer func() {
		config.Cfg.OneRemote = originalConfig
		defaultProfileStore = originalStore
		defaultManager = originalManager
		logoutFindSessionID = originalFind
		logoutForce = originalForce
	}()

	config.Cfg.OneRemote.Mode = "embedded"
	withIdentityProvider(t, &fakeIdentityProvider{
		protected: []ProtectedAccountSummary{{SID: "S-1-5-21-main", Username: "main", SessionID: 1}},
		accounts: map[string]ProtectedAccountSummary{
			"logout-user": {SID: "S-1-5-21-logout", Username: "logout-user"},
		},
		sessions: map[uint32]ProtectedAccountSummary{
			12: {SID: "S-1-5-21-logout", Username: "logout-user", SessionID: 12},
		},
	})
	store := NewProfileStore(filepath.Join(t.TempDir(), "profiles.json"))
	profile, err := store.Create(ProfileInput{Name: "Logout", Username: "logout-user", Password: "pw"})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	factory := &fakeClientFactory{queue: []*fakeSessionClient{newFakeSessionClient(nil)}}
	manager := NewSessionManager(store, func() int { return 3389 }, factory.create)
	defaultProfileStore = store
	defaultManager = manager
	if err := manager.StartProfile(profile.ID); err != nil {
		t.Fatalf("StartProfile() error = %v", err)
	}
	logoutFindSessionID = func(username string) (string, error) { return "12", nil }
	logoffCalled := false
	logoutForce = func(sessionID string) error {
		logoffCalled = true
		status := sessionState(manager, profile.ID)
		if status.Desired || status.State != SessionStopped {
			t.Fatalf("manager status at logoff = %+v", status)
		}
		return nil
	}

	body, _ := json.Marshal(map[string]string{"profileId": profile.ID})
	recorder := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(recorder)
	context.Request = httptest.NewRequest(http.MethodPost, "/api/oneRemote/logoff", bytes.NewReader(body))
	context.Request.Header.Set("Content-Type", "application/json")
	LogoutMultiUser(context)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status code = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	if !logoffCalled {
		t.Fatal("logoff was not called")
	}
}

func TestLegacyLogoutInputsStopManagedProfileBeforeLogoff(t *testing.T) {
	tests := []struct {
		name          string
		requestTarget string
		wantFindCalls int
	}{
		{name: "session id", requestTarget: "/api/oneRemote/logoff?id=12&username=wrong-user", wantFindCalls: 0},
		{name: "username", requestTarget: "/api/oneRemote/logoff?username=logout-user", wantFindCalls: 1},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			gin.SetMode(gin.TestMode)
			originalStore := defaultProfileStore
			originalManager := defaultManager
			originalFind := logoutFindSessionID
			originalForce := logoutForce
			defer func() {
				defaultProfileStore = originalStore
				defaultManager = originalManager
				logoutFindSessionID = originalFind
				logoutForce = originalForce
			}()

			withIdentityProvider(t, &fakeIdentityProvider{
				protected: []ProtectedAccountSummary{{SID: "S-1-5-21-main", Username: "main", SessionID: 1}},
				sessions: map[uint32]ProtectedAccountSummary{
					12: {SID: "S-1-5-21-logout", Username: "logout-user", SessionID: 12},
				},
			})
			store := NewProfileStore(filepath.Join(t.TempDir(), "profiles.json"))
			profile, err := store.Create(ProfileInput{Name: "Logout", Username: "logout-user", Password: "pw"})
			if err != nil {
				t.Fatalf("Create() error = %v", err)
			}
			client := newFakeSessionClient(nil)
			factory := &fakeClientFactory{queue: []*fakeSessionClient{client}}
			manager := NewSessionManager(store, func() int { return 3389 }, factory.create)
			defaultProfileStore = store
			defaultManager = manager
			if err := manager.StartProfile(profile.ID); err != nil {
				t.Fatalf("StartProfile() error = %v", err)
			}

			findCalls := 0
			logoutFindSessionID = func(username string) (string, error) {
				findCalls++
				if username != "logout-user" {
					t.Fatalf("FindSessionIDByUsername() username = %q", username)
				}
				return "12", nil
			}
			logoffCalled := false
			logoutForce = func(sessionID string) error {
				logoffCalled = true
				if sessionID != "12" {
					t.Fatalf("ForceLogoff() sessionID = %q", sessionID)
				}
				status := sessionState(manager, profile.ID)
				if status.Desired || status.State != SessionStopped {
					t.Fatalf("manager status at logoff = %+v", status)
				}
				return nil
			}

			recorder := httptest.NewRecorder()
			context, _ := gin.CreateTestContext(recorder)
			context.Request = httptest.NewRequest(http.MethodPost, test.requestTarget, nil)
			LogoutMultiUser(context)
			if recorder.Code != http.StatusOK {
				t.Fatalf("status code = %d, body = %s", recorder.Code, recorder.Body.String())
			}
			if findCalls != test.wantFindCalls {
				t.Fatalf("FindSessionIDByUsername() calls = %d, want %d", findCalls, test.wantFindCalls)
			}
			if !logoffCalled {
				t.Fatal("ForceLogoff() was not called")
			}

			client.triggerDisconnect(nil)
			time.Sleep(20 * time.Millisecond)
			if factory.count() != 1 {
				t.Fatalf("client factory count after stale disconnect = %d, want 1", factory.count())
			}
		})
	}
}

func TestLegacyLogoutRejectsProtectedSessionBeforeStoppingManager(t *testing.T) {
	gin.SetMode(gin.TestMode)
	originalStore := defaultProfileStore
	originalManager := defaultManager
	originalForce := logoutForce
	defer func() {
		defaultProfileStore = originalStore
		defaultManager = originalManager
		logoutForce = originalForce
	}()

	withIdentityProvider(t, &fakeIdentityProvider{
		protected: []ProtectedAccountSummary{{SID: "S-1-5-21-main", Username: "main", SessionID: 1}},
		sessions: map[uint32]ProtectedAccountSummary{
			12: {SID: "S-1-5-21-main", Username: "main", SessionID: 12},
		},
	})
	store := NewProfileStore(filepath.Join(t.TempDir(), "profiles.json"))
	profile, err := store.Create(ProfileInput{Name: "Main", Username: "main", Password: "pw"})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	factory := &fakeClientFactory{queue: []*fakeSessionClient{newFakeSessionClient(nil)}}
	manager := NewSessionManager(store, func() int { return 3389 }, factory.create)
	defaultProfileStore = store
	defaultManager = manager
	if err := manager.StartProfile(profile.ID); err != nil {
		t.Fatalf("StartProfile() error = %v", err)
	}
	logoffCalled := false
	logoutForce = func(string) error {
		logoffCalled = true
		return nil
	}

	recorder := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(recorder)
	context.Request = httptest.NewRequest(http.MethodPost, "/api/oneRemote/logoff?id=12", nil)
	LogoutMultiUser(context)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status code = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	if logoffCalled {
		t.Fatal("ForceLogoff() was called for a protected session")
	}
	status := sessionState(manager, profile.ID)
	if !status.Desired || status.State != SessionConnected {
		t.Fatalf("protected manager status changed = %+v", status)
	}
}

func TestLogoffOneRemoteUserStopsMatchingManagedProfile(t *testing.T) {
	originalStore := defaultProfileStore
	originalManager := defaultManager
	originalFind := logoutFindSessionID
	originalForce := logoutForce
	defer func() {
		defaultProfileStore = originalStore
		defaultManager = originalManager
		logoutFindSessionID = originalFind
		logoutForce = originalForce
	}()

	withIdentityProvider(t, &fakeIdentityProvider{
		protected: []ProtectedAccountSummary{{SID: "S-1-5-21-main", Username: "main", SessionID: 1}},
		sessions: map[uint32]ProtectedAccountSummary{
			12: {SID: "S-1-5-21-logout", Username: "logout-user", SessionID: 12},
		},
	})
	store := NewProfileStore(filepath.Join(t.TempDir(), "profiles.json"))
	profile, err := store.Create(ProfileInput{Name: "Managed", Username: "logout-user", Password: "pw"})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	factory := &fakeClientFactory{queue: []*fakeSessionClient{newFakeSessionClient(nil)}}
	manager := NewSessionManager(store, func() int { return 3389 }, factory.create)
	defaultProfileStore = store
	defaultManager = manager
	if err := manager.StartProfile(profile.ID); err != nil {
		t.Fatalf("StartProfile() error = %v", err)
	}
	logoutFindSessionID = func(username string) (string, error) {
		if username != "logout-user" {
			t.Fatalf("FindSessionIDByUsername() username = %q", username)
		}
		return "12", nil
	}
	logoutForce = func(string) error {
		status := sessionState(manager, profile.ID)
		if status.Desired || status.State != SessionStopped {
			t.Fatalf("manager status at logoff = %+v", status)
		}
		return nil
	}

	if err := LogoffOneRemoteUser("Managed"); err != nil {
		t.Fatalf("LogoffOneRemoteUser() error = %v", err)
	}
}

func TestLogoutProfileRejectsProtectedAccountBeforeStoppingManager(t *testing.T) {
	gin.SetMode(gin.TestMode)
	originalConfig := config.Cfg.OneRemote
	originalStore := defaultProfileStore
	originalManager := defaultManager
	defer func() {
		config.Cfg.OneRemote = originalConfig
		defaultProfileStore = originalStore
		defaultManager = originalManager
	}()

	config.Cfg.OneRemote.Mode = "embedded"
	store := NewProfileStore(filepath.Join(t.TempDir(), "profiles.json"))
	profile, err := store.Create(ProfileInput{Name: "Main", Username: "main", Password: "pw"})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	factory := &fakeClientFactory{queue: []*fakeSessionClient{newFakeSessionClient(nil)}}
	manager := NewSessionManager(store, func() int { return 3389 }, factory.create)
	defaultProfileStore = store
	defaultManager = manager
	withIdentityProvider(t, &fakeIdentityProvider{
		protected: []ProtectedAccountSummary{{SID: "S-1-5-21-main", Username: "main", SessionID: 1}},
		accounts: map[string]ProtectedAccountSummary{
			"main": {SID: "S-1-5-21-main", Username: "main"},
		},
	})
	if err := manager.StartProfile(profile.ID); err != nil {
		t.Fatalf("StartProfile() error = %v", err)
	}

	body, _ := json.Marshal(map[string]string{"profileId": profile.ID})
	recorder := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(recorder)
	context.Request = httptest.NewRequest(http.MethodPost, "/api/oneRemote/logoff", bytes.NewReader(body))
	context.Request.Header.Set("Content-Type", "application/json")
	LogoutMultiUser(context)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status code = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	status := sessionState(manager, profile.ID)
	if !status.Desired || status.State != SessionConnected {
		t.Fatalf("protected manager status changed = %+v", status)
	}
}

func TestWriteProfileErrorMapsConcurrentSessionFailureToConflict(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(recorder)

	writeProfileError(context, ErrRDPConcurrentSessionsUnavailable)

	if recorder.Code != http.StatusConflict {
		t.Fatalf("status code = %d, body = %s", recorder.Code, recorder.Body.String())
	}
}

func TestWriteProfileErrorMapsDisabledFeatureToForbidden(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(recorder)

	writeProfileError(context, ErrRDPFeatureDisabled)

	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status code = %d, body = %s", recorder.Code, recorder.Body.String())
	}
}

func TestLegacyStartEndpointUsesExternalOneRemoteWhenEmbeddedRDPIsDisabled(t *testing.T) {
	gin.SetMode(gin.TestMode)
	originalConfig := config.Cfg.OneRemote
	originalEnabled := auth.User.SysConfig.RDPEnabled
	originalStarter := externalUserStarter
	defer func() {
		config.Cfg.OneRemote = originalConfig
		auth.User.SysConfig.RDPEnabled = originalEnabled
		externalUserStarter = originalStarter
	}()

	config.Cfg.OneRemote.Mode = "embedded"
	auth.User.SysConfig.RDPEnabled = false
	calledWith := ""
	externalUserStarter = func(reference string) error {
		calledWith = reference
		return nil
	}

	recorder := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(recorder)
	context.Request = httptest.NewRequest(http.MethodPost, "/api/oneRemote/start?launcher=legacy-user", nil)
	StartMultiUser(context)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status code = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	if calledWith != "legacy-user" {
		t.Fatalf("external launcher called with %q", calledWith)
	}
}

func TestEmbeddedProfileStartEndpointHonorsRDPFeatureSwitch(t *testing.T) {
	gin.SetMode(gin.TestMode)
	originalEnabled := auth.User.SysConfig.RDPEnabled
	auth.User.SysConfig.RDPEnabled = false
	t.Cleanup(func() { auth.User.SysConfig.RDPEnabled = originalEnabled })

	body, _ := json.Marshal(map[string]string{"profileId": "embedded-profile"})
	recorder := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(recorder)
	context.Request = httptest.NewRequest(http.MethodPost, "/api/oneRemote/start", bytes.NewReader(body))
	context.Request.Header.Set("Content-Type", "application/json")
	StartMultiUser(context)

	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status code = %d, body = %s", recorder.Code, recorder.Body.String())
	}
}

// TestCleanupDisconnectedProfile 验证可选请求体、重新启动以及错误映射。
func TestCleanupDisconnectedProfile(t *testing.T) {
	for _, test := range []struct {
		name, body            string
		cleanupErr            error
		missing               bool
		wantCode, wantClients int
	}{
		{name: "空请求", wantCode: 200},
		{name: "重新连接", body: `{"reconnect":true}`, wantCode: 200, wantClients: 1},
		{name: "保护账户", cleanupErr: ErrProtectedAccount, wantCode: 403},
		{name: "清理失败不重连", body: `{"reconnect":true}`, cleanupErr: errors.New("清理超时"), wantCode: 500},
		{name: "无效请求", body: `{`, wantCode: 400},
		{name: "不存在", missing: true, wantCode: 404},
	} {
		t.Run(test.name, func(t *testing.T) {
			factory := &fakeClientFactory{}
			manager, id := newTestManager(t, factory)
			original := defaultManager
			defaultManager = manager
			t.Cleanup(func() { defaultManager = original })
			calls := 0
			manager.disconnectedSessionCleanup = func(profile Profile, timeout time.Duration) error {
				calls++
				if profile.ID != id || timeout <= 0 {
					t.Fatal("清理目标或超时无效")
				}
				return test.cleanupErr
			}
			if test.missing {
				id = "missing"
			}
			recorder := httptest.NewRecorder()
			context, _ := gin.CreateTestContext(recorder)
			context.Params = gin.Params{{Key: "id", Value: id}}
			context.Request = httptest.NewRequest(http.MethodPost, "/profiles/"+id+"/cleanup-disconnected", bytes.NewBufferString(test.body))
			context.Request.Header.Set("Content-Type", "application/json")
			CleanupDisconnectedProfile(context)
			if recorder.Code != test.wantCode || factory.count() != test.wantClients {
				t.Fatalf("code=%d clients=%d body=%s", recorder.Code, factory.count(), recorder.Body.String())
			}
			if (test.missing || test.wantCode == 400) && calls != 0 {
				t.Fatal("无效请求触发了清理")
			}
		})
	}
}

// TestMaxConnectionsHTTPAndDesktopStatus 验证 HTTP 冲突和 WebSocket 状态字段透传。
func TestMaxConnectionsHTTPAndDesktopStatus(t *testing.T) {
	recorder := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(recorder)
	writeProfileError(context, errors.Join(ErrRDPConnect, ErrRDPMaxConnections))
	if recorder.Code != http.StatusConflict {
		t.Fatalf("code=%d", recorder.Code)
	}
	status := ManagedSessionStatus{FailureClass: "max_connections", ActionRequired: "cleanup_disconnected", DisconnectedSessionID: 42, CircuitOpen: true, ReconnectAttempts: 2}
	message := desktopStatusMessage(status)
	if message["failureClass"] != "max_connections" || message["retryable"] != false || message["actionRequired"] != "cleanup_disconnected" || message["disconnectedSessionId"] != uint32(42) || message["circuitOpen"] != true || message["reconnectAttempts"] != 2 {
		t.Fatalf("状态字段未透传: %+v", message)
	}
	connectedMessage := desktopStatusMessage(ManagedSessionStatus{State: SessionConnected})
	if connectedMessage["retryable"] != true {
		t.Fatalf("连接状态应可重试: %+v", connectedMessage)
	}
	if _, exists := connectedMessage["disconnectedSessionId"]; exists {
		t.Fatalf("零值断开会话 ID 不应透传: %+v", connectedMessage)
	}
}

func TestGetRDPStatusIncludesCommonStartup(t *testing.T) {
	gin.SetMode(gin.TestMode)
	originalManager := defaultManager
	defaultManager = NewSessionManager(NewProfileStore(filepath.Join(t.TempDir(), "profiles.json")), func() int { return 3389 }, (&fakeClientFactory{}).create)
	t.Cleanup(func() { defaultManager = originalManager })
	withIdentityProvider(t, &fakeIdentityProvider{})

	recorder := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(recorder)
	context.Request = httptest.NewRequest(http.MethodGet, "/api/oneRemote/status", nil)
	GetRDPStatus(context)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status code = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	var response struct {
		Data struct {
			CommonStartup struct {
				Path  string   `json:"path"`
				Items []string `json:"items"`
			} `json:"commonStartup"`
		} `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.Data.CommonStartup.Path == "" || response.Data.CommonStartup.Items == nil {
		t.Fatalf("commonStartup = %+v, want path and items", response.Data.CommonStartup)
	}
}
