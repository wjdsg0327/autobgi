package SessionActions

import (
	"context"
	"errors"
	"strings"
	"time"

	"auto-bgi/OneRemote"
	"auto-bgi/auth"
	"auto-bgi/genshin/sessiontask"
	"gorm.io/gorm"
)

type RuntimeFeatureConfig struct{}

func (RuntimeFeatureConfig) SessionActionsEnabled() bool { return auth.IsSessionActionsEnabled() }
func (RuntimeFeatureConfig) RDPEnabled() bool            { return auth.IsRDPEnabled() }
func (RuntimeFeatureConfig) EmbeddedMode() bool          { return OneRemote.EffectiveMode() == "embedded" }

type OneRemoteProfileProvider struct{}

func NewDefaultService(db *gorm.DB, pendingGroups sessiontask.PendingGroups) (*Service, error) {
	nativeScheduler, schedulerErr := NewScheduler()
	var scheduler Scheduler = nativeScheduler
	if schedulerErr != nil {
		scheduler = unavailableScheduler{err: schedulerErr}
	}
	feature := RuntimeFeatureConfig{}
	store := NewStore(db)
	coordinator := NewCoordinator(store, NewOneRemoteProfileProvider(), NativeSessionProvider{}, scheduler, feature)
	coordinator.pendingGroups = pendingGroups
	service := NewService(store, coordinator, feature)
	service.RuntimeError = schedulerErr
	return service, nil
}

type unavailableScheduler struct{ err error }

func (s unavailableScheduler) failure() error {
	if s.err == nil {
		return errors.New("Task Scheduler is unavailable")
	}
	return s.err
}

func (s unavailableScheduler) Launch(context.Context, LaunchSpec) (ScheduledLaunch, error) {
	return ScheduledLaunch{}, s.failure()
}
func (s unavailableScheduler) IsTaskRunning(context.Context, string, string) (bool, error) {
	return false, s.failure()
}
func (s unavailableScheduler) DeleteTaskIfIdle(context.Context, string) (bool, error) {
	return false, s.failure()
}
func (s unavailableScheduler) CleanupStale(context.Context, time.Time) (CleanupResult, error) {
	return CleanupResult{}, s.failure()
}

func NewOneRemoteProfileProvider() *OneRemoteProfileProvider {
	return &OneRemoteProfileProvider{}
}

func (p *OneRemoteProfileProvider) GetProfile(_ context.Context, id string) (ProfileIdentity, error) {
	profile, err := OneRemote.GetRDPProfileIdentity(strings.TrimSpace(id))
	if err != nil {
		return ProfileIdentity{}, err
	}
	return ProfileIdentity{ID: profile.ID, Name: profile.Name, Username: profile.Username, Domain: profile.Domain,
		SID: profile.SID, SessionActionIDs: profile.SessionActionIDs}, nil
}

func (p *OneRemoteProfileProvider) StartProfile(_ context.Context, id string) error {
	return OneRemote.EnsureRDPProfileForSessionAction(id)
}
