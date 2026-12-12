package SessionActions

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"

	"auto-bgi/autoLog"
)

// TriggerConfig is the small, stable payload persisted by integrations that
// can start a session action (for example TaskCron and LogKeyword).  Keep this
// shape independent from the HTTP request type so those integrations do not
// need to depend on the web layer.
type TriggerConfig struct {
	ProfileID string `json:"profileId"`
	ActionID  string `json:"actionId"`
}

var (
	// ErrInvalidTriggerConfig identifies malformed integration payloads.  The
	// parser deliberately rejects unknown fields and trailing JSON values so a
	// typo cannot silently select a different action.
	ErrInvalidTriggerConfig = errors.New("invalid session action trigger config")
	// ErrRuntimeServiceUnavailable is returned while the process is starting or
	// after it has begun shutting down.  Keep an alias with a shorter name for
	// callers that only need to test service availability.
	ErrRuntimeServiceUnavailable = errors.New("session action service is not initialized")
	ErrServiceNotInitialized     = ErrRuntimeServiceUnavailable
)

var runtimeServiceState struct {
	sync.RWMutex
	service *Service
}

// SetRuntimeService publishes the process-wide service used by non-HTTP
// integrations.  A nil value unregisters the service during shutdown.
func SetRuntimeService(service *Service) {
	runtimeServiceState.Lock()
	runtimeServiceState.service = service
	runtimeServiceState.Unlock()
}

// ParseTriggerConfig parses the JSON persisted by TaskCron and LogKeyword.
// It requires exactly one object with the two documented, case-sensitive
// fields, rejects duplicate/unknown fields and rejects trailing JSON values.
func ParseTriggerConfig(data string) (TriggerConfig, error) {
	var config TriggerConfig
	decoder := json.NewDecoder(bytes.NewReader([]byte(data)))
	first, err := decoder.Token()
	if err != nil {
		return config, invalidTriggerConfig("payload must be a JSON object")
	}
	if delimiter, ok := first.(json.Delim); !ok || delimiter != '{' {
		return config, invalidTriggerConfig("payload must be a JSON object")
	}

	seen := make(map[string]struct{}, 2)
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return TriggerConfig{}, invalidTriggerConfig("payload contains an invalid field name")
		}
		name, ok := token.(string)
		if !ok {
			return TriggerConfig{}, invalidTriggerConfig("payload contains an invalid field name")
		}
		if _, duplicate := seen[name]; duplicate {
			return TriggerConfig{}, invalidTriggerConfig("duplicate field %q", name)
		}
		seen[name] = struct{}{}

		var raw json.RawMessage
		if err := decoder.Decode(&raw); err != nil {
			return TriggerConfig{}, invalidTriggerConfig("field %q has an invalid value", name)
		}
		switch name {
		case "profileId":
			if err := json.Unmarshal(raw, &config.ProfileID); err != nil {
				return TriggerConfig{}, invalidTriggerConfig("field %q must be a string", name)
			}
		case "actionId":
			if err := json.Unmarshal(raw, &config.ActionID); err != nil {
				return TriggerConfig{}, invalidTriggerConfig("field %q must be a string", name)
			}
		default:
			return TriggerConfig{}, invalidTriggerConfig("unknown field %q", name)
		}
	}
	last, err := decoder.Token()
	if err != nil {
		return TriggerConfig{}, invalidTriggerConfig("payload must contain a complete JSON object")
	}
	if delimiter, ok := last.(json.Delim); !ok || delimiter != '}' {
		return TriggerConfig{}, invalidTriggerConfig("payload must contain a complete JSON object")
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		return TriggerConfig{}, invalidTriggerConfig("payload must contain exactly one JSON object")
	}

	config.ProfileID = strings.TrimSpace(config.ProfileID)
	config.ActionID = strings.TrimSpace(config.ActionID)
	if config.ProfileID == "" || config.ActionID == "" {
		return TriggerConfig{}, invalidTriggerConfig("profileId and actionId are required")
	}
	return config, nil
}

func invalidTriggerConfig(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidTriggerConfig, fmt.Sprintf(format, args...))
}

// EnqueueFromData validates an integration payload and queues the selected
// action through the same coordinator used by the HTTP API. A duplicate
// active run returns the existing run view together with ErrAlreadyRunning;
// callers can report it as an idempotent trigger instead of a launch failure.
func EnqueueFromData(ctx context.Context, data, operator string) (RunView, error) {
	config, err := ParseTriggerConfig(data)
	if err != nil {
		return RunView{}, err
	}
	return enqueueRuntimeAction(ctx, config, operator, nil)
}

func EnqueueBoundAction(ctx context.Context, profileID, actionID, domain, username string) error {
	if ctx == nil || strings.TrimSpace(username) == "" {
		return fmt.Errorf("%w: a bound action requires its connected account and context", ErrSessionChanged)
	}
	account := ProfileIdentity{Domain: strings.TrimSpace(domain), Username: strings.TrimSpace(username)}
	if account.Domain == "" {
		account.Domain = "."
	}
	_, err := enqueueRuntimeAction(ctx, TriggerConfig{ProfileID: profileID, ActionID: actionID}, "rdp-profile-start", &account)
	if errors.Is(err, ErrAlreadyRunning) {
		return nil
	}
	return err
}

func enqueueRuntimeAction(ctx context.Context, config TriggerConfig, operator string, connectedAccount *ProfileIdentity) (RunView, error) {
	runtimeServiceState.RLock()
	defer runtimeServiceState.RUnlock()
	service := runtimeServiceState.service
	if service == nil || service.Coordinator == nil {
		return RunView{}, ErrRuntimeServiceUnavailable
	}
	if !service.Coordinator.Enabled() {
		return RunView{}, ErrDisabled
	}
	if service.RuntimeError != nil {
		if errors.Is(service.RuntimeError, ErrSchedulerUnavailable) {
			return RunView{}, service.RuntimeError
		}
		return RunView{}, fmt.Errorf("%w: %v", ErrSchedulerUnavailable, service.RuntimeError)
	}
	if ctx == nil {
		ctx = context.Background()
	}
	var connectedSID string
	if connectedAccount != nil {
		if !StrongCredentialsConfigured() {
			return RunView{}, fmt.Errorf("%w: strong credentials required", ErrDisabled)
		}
		sid, err := service.Coordinator.sessions.ResolveAccountSID(ctx, connectedAccount.Domain, connectedAccount.Username)
		if err != nil {
			return RunView{}, err
		}
		if connectedSID = strings.TrimSpace(sid); connectedSID == "" {
			return RunView{}, fmt.Errorf("%w: connected account has no SID", ErrSessionChanged)
		}
	}
	run, err := service.Coordinator.enqueue(ctx, EnqueueRequest{
		ProfileID: config.ProfileID,
		ActionID:  config.ActionID,
		Operator:  strings.TrimSpace(operator),
	}, connectedSID)
	if errors.Is(err, ErrAlreadyRunning) {
		if autoLog.Sugar != nil {
			autoLog.Sugar.Infof("[SessionActions] trigger skipped duplicate run=%s action=%s profile=%s operator=%q", run.ID, run.ActionID, run.ProfileID, strings.TrimSpace(operator))
		}
		return run, err
	}
	return run, err
}
