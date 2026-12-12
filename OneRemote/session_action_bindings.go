package OneRemote

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
)

type SessionActionEnqueuer func(ctx context.Context, profileID, actionID, domain, username string) error

type NativeActionDescriptor struct {
	ID          string
	Name        string
	Description string
}

var nativeActionCatalogState struct {
	sync.RWMutex
	provider func([]string) []NativeActionDescriptor
}

func SetNativeActionCatalogProvider(provider func([]string) []NativeActionDescriptor) {
	nativeActionCatalogState.Lock()
	nativeActionCatalogState.provider = provider
	nativeActionCatalogState.Unlock()
}

func NativeActionCatalog(ids []string) []NativeActionDescriptor {
	result := make([]NativeActionDescriptor, 0, len(ids))
	if len(ids) == 0 {
		return result
	}
	nativeActionCatalogState.RLock()
	provider := nativeActionCatalogState.provider
	nativeActionCatalogState.RUnlock()
	if provider == nil {
		for _, id := range ids {
			if id != "" {
				result = append(result, NativeActionDescriptor{ID: id, Name: id})
			}
		}
		return result
	}
	bound := make(map[string]bool, len(ids))
	for _, id := range ids {
		bound[id] = id != ""
	}
	for _, item := range provider(append([]string(nil), ids...)) {
		if bound[item.ID] {
			result = append(result, item)
			delete(bound, item.ID)
		}
	}
	return result
}

func SetSessionActionEnqueuer(enqueue SessionActionEnqueuer) {
	defaultManager.mu.Lock()
	defaultManager.enqueueBoundAction = enqueue
	defaultManager.mu.Unlock()
}

// RunBoundActions queues the programs bound to a connected RDP profile.
func (m *SessionManager) RunBoundActions(profileID string) error {
	profile, err := m.store.Get(profileID)
	if err != nil {
		return err
	}
	if len(profile.SessionActionIDs) == 0 {
		return errors.New("该 RDP 档案没有绑定预定程序")
	}

	ctx, enqueue, err := m.boundActionTarget(profileID)
	if err != nil {
		return err
	}
	return runBoundActions(ctx, profile, enqueue)
}

func runBoundActions(ctx context.Context, profile Profile, enqueue SessionActionEnqueuer) error {
	var failures []error
	for _, actionID := range profile.SessionActionIDs {
		if ctx.Err() != nil { return ctx.Err() }
		if err := runBoundActionWithEnqueuer(ctx, profile, actionID, enqueue); err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

func (m *SessionManager) RunBoundAction(profileID, actionID string) error {
	profile, err := m.store.Get(profileID)
	if err != nil {
		return err
	}
	actionID = strings.TrimSpace(actionID)
	if actionID == "" {
		return errors.New("预定程序不能为空")
	}
	for _, boundID := range profile.SessionActionIDs {
		if boundID != actionID {
			continue
		}
		ctx, enqueue, err := m.boundActionTarget(profileID)
		if err != nil {
			return err
		}
		return runBoundActionWithEnqueuer(ctx, profile, actionID, enqueue)
	}
	return fmt.Errorf("预定程序未绑定到该 RDP 档案: %s", actionID)
}

func (m *SessionManager) boundActionTarget(profileID string) (context.Context, SessionActionEnqueuer, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.sessions[profileID]
	if s == nil || !s.Desired || s.State != SessionConnected || s.actionContext == nil {
		return nil, nil, ErrDesktopUnavailable
	}
	return s.actionContext, m.enqueueBoundAction, nil
}

func runBoundActionWithEnqueuer(ctx context.Context, profile Profile, actionID string, enqueue SessionActionEnqueuer) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if enqueue == nil {
		return errors.New("预定程序服务未就绪")
	}
	if err := enqueue(ctx, profile.ID, actionID, profile.Domain, profile.Username); err != nil {
		return fmt.Errorf("%s: %w", actionID, err)
	}
	return nil
}
