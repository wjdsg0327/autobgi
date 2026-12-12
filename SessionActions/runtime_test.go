package SessionActions

import (
	"context"
	"errors"
	"testing"
)

func TestParseTriggerConfig(t *testing.T) {
	tests := []struct {
		name    string
		payload string
		want    TriggerConfig
		wantErr bool
	}{
		{name: "valid", payload: `{"profileId":" profile-1 ","actionId":"action-1"}`, want: TriggerConfig{ProfileID: "profile-1", ActionID: "action-1"}},
		{name: "missing profile", payload: `{"actionId":"action-1"}`, wantErr: true},
		{name: "empty action", payload: `{"profileId":"profile-1","actionId":"  "}`, wantErr: true},
		{name: "unknown field", payload: `{"profileId":"profile-1","actionId":"action-1","extra":true}`, wantErr: true},
		{name: "duplicate field", payload: `{"profileId":"profile-1","profileId":"profile-2","actionId":"action-1"}`, wantErr: true},
		{name: "trailing value", payload: `{"profileId":"profile-1","actionId":"action-1"}{}`, wantErr: true},
		{name: "trailing text", payload: `{"profileId":"profile-1","actionId":"action-1"} trailing`, wantErr: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := ParseTriggerConfig(test.payload)
			if test.wantErr {
				if err == nil || !errors.Is(err, ErrInvalidTriggerConfig) {
					t.Fatalf("ParseTriggerConfig() error = %v, want ErrInvalidTriggerConfig", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseTriggerConfig() error = %v", err)
			}
			if got != test.want {
				t.Fatalf("ParseTriggerConfig() = %#v, want %#v", got, test.want)
			}
		})
	}
}

func TestEnqueueFromDataWithoutRuntimeService(t *testing.T) {
	SetRuntimeService(nil)
	_, err := EnqueueFromData(context.Background(), `{"profileId":"profile-1","actionId":"action-1"}`, "task-cron")
	if !errors.Is(err, ErrRuntimeServiceUnavailable) {
		t.Fatalf("EnqueueFromData() error = %v, want ErrRuntimeServiceUnavailable", err)
	}
}

type runtimeTestFeature bool

func (f runtimeTestFeature) SessionActionsEnabled() bool { return bool(f) }
func (f runtimeTestFeature) RDPEnabled() bool            { return bool(f) }
func (f runtimeTestFeature) EmbeddedMode() bool          { return bool(f) }

func TestEnqueueFromDataDisabled(t *testing.T) {
	service := NewService(nil, NewCoordinator(nil, nil, nil, nil, runtimeTestFeature(false)), runtimeTestFeature(false))
	SetRuntimeService(service)
	t.Cleanup(func() { SetRuntimeService(nil) })
	_, err := EnqueueFromData(context.Background(), `{"profileId":"profile-1","actionId":"action-1"}`, "task-cron")
	if !errors.Is(err, ErrDisabled) {
		t.Fatalf("EnqueueFromData() error = %v, want ErrDisabled", err)
	}
}

func TestEnqueueFromDataSchedulerUnavailable(t *testing.T) {
	service := NewService(nil, NewCoordinator(nil, nil, nil, nil, runtimeTestFeature(true)), runtimeTestFeature(true))
	service.RuntimeError = ErrSchedulerUnavailable
	SetRuntimeService(service)
	t.Cleanup(func() { SetRuntimeService(nil) })
	_, err := EnqueueFromData(context.Background(), `{"profileId":"profile-1","actionId":"action-1"}`, "task-cron")
	if !errors.Is(err, ErrSchedulerUnavailable) {
		t.Fatalf("EnqueueFromData() error = %v, want ErrSchedulerUnavailable", err)
	}
}
