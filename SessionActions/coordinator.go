package SessionActions

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"auto-bgi/autoLog"
	"auto-bgi/genshin/sessiontask"
	"auto-bgi/models"
	"github.com/google/uuid"
)

type EnqueueRequest struct {
	ProfileID string
	ActionID  string
	Operator  string
	ClientIP  string
	OverrideTargetName *string
	OverrideGroupNames []string
}

type Coordinator struct {
	store     *Store
	profiles  ProfileProvider
	sessions  SessionProvider
	scheduler Scheduler
	feature   FeatureConfig
	pendingGroups sessiontask.PendingGroups
	now       func() time.Time
	wait      time.Duration
	poll      time.Duration
	mu        sync.Mutex
	closing   bool
	boundRuns map[string]context.CancelFunc
	boundWG   sync.WaitGroup
}

func NewCoordinator(store *Store, profiles ProfileProvider, sessions SessionProvider, scheduler Scheduler, feature FeatureConfig) *Coordinator {
	return &Coordinator{store: store, profiles: profiles, sessions: sessions, scheduler: scheduler,
		feature: feature, now: time.Now, wait: 10 * time.Second, poll: 250 * time.Millisecond}
}

func (c *Coordinator) Enabled() bool {
	return c != nil && c.feature != nil && c.feature.SessionActionsEnabled() && c.feature.RDPEnabled() && c.feature.EmbeddedMode()
}

func (c *Coordinator) Enqueue(ctx context.Context, request EnqueueRequest) (RunView, error) {
	return c.enqueue(ctx, request, "")
}

func (c *Coordinator) enqueue(ctx context.Context, request EnqueueRequest, connectedSID string) (RunView, error) {
	if !c.Enabled() {
		return RunView{}, ErrDisabled
	}
	request.ProfileID = strings.TrimSpace(request.ProfileID)
	request.ActionID = strings.TrimSpace(request.ActionID)
	if request.ProfileID == "" || request.ActionID == "" {
		return RunView{}, errors.New("profileId and actionId are required")
	}
	template, err := c.enabledTemplate(request.ActionID)
	if err != nil {
		return RunView{}, err
	}
	if err := template.overrideTarget(request.OverrideTargetName, request.OverrideGroupNames); err != nil {
		return RunView{}, err
	}
	profile, err := c.profileIdentity(ctx, request.ProfileID)
	if err != nil {
		return RunView{}, err
	}
	requiredBinding := ""
	if connectedSID != "" {
		if err := checkBinding(profile, connectedSID, template.ID); err != nil {
			return RunView{}, err
		}
		requiredBinding = template.ID
	} else if request.OverrideTargetName != nil || request.OverrideGroupNames != nil {
		if !slices.Contains(profile.SessionActionIDs, template.ID) {
			return RunView{}, fmt.Errorf("%w: 仅能为已绑定的预定程序临时更改任务", ErrInvalidTemplate)
		}
		requiredBinding = template.ID
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closing {
		return RunView{}, ErrSchedulerClosed
	}
	active, err := c.findDuplicate(ctx, profile.ID, request.ActionID)
	if err != nil {
		return RunView{}, err
	}
	if active != nil {
		return runView(*active), ErrAlreadyRunning
	}
	if _, err := c.findSession(ctx, profile.SID); err != nil && !errors.Is(err, ErrNoSession) {
		return RunView{}, err
	}
	if err := ctx.Err(); err != nil {
		return RunView{}, err
	}
	now := c.now()
	run := models.SessionActionRun{
		ID: uuid.NewString(), ActionID: template.ID, ActionName: template.Name,
		ProfileID: profile.ID, ProfileName: profile.Name, TargetAccount: profile.Account(),
		Operator: strings.TrimSpace(request.Operator), ClientIP: request.ClientIP,
		Status: RunQueued, CreatedAt: now, UpdatedAt: now,
	}
	if err := c.store.CreateRun(&run); err != nil {
		return RunView{}, err
	}
	view := runView(run)
	if connectedSID == "" {
		go c.process(context.Background(), run, template, profile, requiredBinding, false)
	} else {
		workerCtx, cancel := context.WithCancel(ctx)
		if c.boundRuns == nil {
			c.boundRuns = make(map[string]context.CancelFunc)
		}
		c.boundRuns[run.ID] = cancel
		c.boundWG.Add(1)
		go func() {
			defer c.boundWG.Done()
			defer func() {
				cancel()
				c.mu.Lock()
				delete(c.boundRuns, run.ID)
				c.mu.Unlock()
			}()
			c.process(workerCtx, run, template, profile, requiredBinding, true)
		}()
	}
	return view, nil
}

func (c *Coordinator) closeBoundRuns() {
	c.mu.Lock()
	c.closing = true
	for _, cancel := range c.boundRuns {
		cancel()
	}
	c.mu.Unlock()
	c.boundWG.Wait() // targeted rollbacks must finish before the STA is closed
}

func (c *Coordinator) enabledTemplate(actionID string) (TemplateView, error) {
	template, err := c.store.GetTemplate(actionID)
	if err == nil && !template.Enabled {
		err = ErrTemplateNotFound
	}
	return template, err
}

func (c *Coordinator) profileIdentity(ctx context.Context, profileID string) (ProfileIdentity, error) {
	profile, err := c.profiles.GetProfile(ctx, profileID)
	if err != nil {
		return ProfileIdentity{}, fmt.Errorf("%w: %v", ErrProfileNotFound, err)
	}
	if strings.TrimSpace(profile.SID) == "" {
		profile.SID, err = c.sessions.ResolveAccountSID(ctx, profile.Domain, profile.Username)
		if err != nil {
			return ProfileIdentity{}, err
		}
	}
	profile.SID = strings.TrimSpace(profile.SID)
	if profile.SID == "" {
		return ProfileIdentity{}, fmt.Errorf("%w: profile account has no SID", ErrSessionChanged)
	}
	return profile, nil
}

func checkBinding(profile ProfileIdentity, connectedSID, actionID string) error {
	if !strings.EqualFold(profile.SID, connectedSID) {
		return fmt.Errorf("%w: connected account differs from profile account", ErrSessionChanged)
	}
	if !slices.Contains(profile.SessionActionIDs, actionID) {
		return fmt.Errorf("%w: action is no longer bound to this profile", ErrSessionChanged)
	}
	return nil
}

func (c *Coordinator) verifyProfile(ctx context.Context, expected ProfileIdentity, boundActionID string) error {
	current, err := c.profileIdentity(ctx, expected.ID)
	if err != nil {
		return err
	}
	if boundActionID != "" {
		return checkBinding(current, expected.SID, boundActionID)
	}
	if !strings.EqualFold(current.SID, expected.SID) ||
		!strings.EqualFold(strings.TrimSpace(current.Username), strings.TrimSpace(expected.Username)) ||
		!strings.EqualFold(strings.TrimSpace(current.Domain), strings.TrimSpace(expected.Domain)) {
		return fmt.Errorf("%w: RDP profile identity changed after the request was accepted", ErrSessionChanged)
	}
	return nil
}

func cleanupScheduledLaunch(ctx context.Context, scheduler Scheduler, launch ScheduledLaunch) (bool, error) {
	if launch.TaskPath == "" {
		return true, nil
	}
	if scheduler == nil {
		return false, ErrSchedulerUnavailable
	}
	if cleaner, ok := scheduler.(LaunchCleanupScheduler); ok {
		return cleaner.CleanupLaunch(ctx, launch)
	}
	return scheduler.DeleteTaskIfIdle(ctx, launch.TaskPath)
}

func withLaunchCleanupResult(cause error, cleaned bool, cleanupErr error) error {
	if cleaned && cleanupErr == nil {
		return cause
	}
	if cleanupErr == nil {
		cleanupErr = ErrTaskRunning
	}
	if !errors.Is(cause, ErrLaunchUnconfirmed) {
		cause = fmt.Errorf("%w: %w", ErrLaunchUnconfirmed, cause)
	}
	return fmt.Errorf("%w; temporary task cleanup: %w", cause, cleanupErr)
}

func (c *Coordinator) findDuplicate(ctx context.Context, profileID, actionID string) (*models.SessionActionRun, error) {
	runs, err := c.store.FindPotentiallyActive(profileID, actionID)
	if err != nil {
		return nil, err
	}
	for i := range runs {
		if runs[i].Status != RunLaunched && runs[i].Status != RunLaunchUnconfirmed {
			return &runs[i], nil
		}
		// Dedupe is task-wide and must never stop an instance, even if one
		// appears between this inspection and the idle-only delete.
		running, inspectErr := c.scheduler.IsTaskRunning(ctx, runs[i].TaskPath, "")
		if inspectErr != nil || running {
			return &runs[i], nil
		}
		deleted, deleteErr := c.scheduler.DeleteTaskIfIdle(ctx, runs[i].TaskPath)
		if deleteErr != nil || !deleted {
			return &runs[i], nil
		}
		if err := c.store.RetireTaskTracking(runs[i].ID, c.now()); err != nil {
			return nil, err
		}
	}
	return nil, nil
}

func (c *Coordinator) process(parent context.Context, run models.SessionActionRun, template TemplateView, profile ProfileIdentity, boundActionID string, sessionOwned bool) {
	defer func() {
		if recovered := recover(); recovered != nil {
			switch run.Status {
			case RunLaunching:
				_ = c.unconfirmed(&run, ErrLaunchUnconfirmed)
			case RunLaunched, RunLaunchUnconfirmed, RunFailed:
			default:
				_ = c.fail(&run, errors.New("launch worker stopped unexpectedly"))
			}
		}
	}()
	ctx, cancel := context.WithTimeout(parent, c.wait+30*time.Second)
	defer cancel()
	input, err := ValidateTemplate(TemplateInput{Name: template.Name, Description: template.Description,
		Kind: template.Kind, ExecutablePath: template.ExecutablePath, Arguments: template.Arguments,
		OneDragonName: template.OneDragonName, GroupNames: template.GroupNames,
		WorkingDirectory: template.WorkingDirectory, Enabled: &template.Enabled})
	if err != nil {
		c.fail(&run, err)
		return
	}
	if err = c.verifyProfile(ctx, profile, boundActionID); err != nil {
		c.fail(&run, err)
		return
	}
	sid := profile.SID

	session, err := c.findSession(ctx, sid)
	if errors.Is(err, ErrNoSession) {
		if !sessionOwned {
			if err = c.setStatus(&run, RunStartingProfile); err != nil {
				c.persistenceFailure(&run)
				return
			}
			if err = c.profiles.StartProfile(ctx, profile.ID); err != nil {
				_ = c.fail(&run, err)
				return
			}
			now := c.now()
			run.ProfileStartedAt = &now
		}
		if err = c.setStatus(&run, RunWaitingForSession); err != nil {
			c.persistenceFailure(&run)
			return
		}
		session, err = c.waitForSession(ctx, sid)
	}
	if err != nil {
		_ = c.fail(&run, err)
		return
	}
	now := c.now()
	run.SessionDiscoveredAt = &now
	run.SessionID = session.ID
	run.TaskPath = `\ABGI\InteractiveLaunch\` + run.ID
	if err = c.setStatus(&run, RunRegistering); err != nil {
		c.persistenceFailure(&run)
		return
	}

	verified, err := c.findSession(ctx, sid)
	if err != nil || verified.ID != session.ID {
		if err != nil {
			err = fmt.Errorf("%w: %v", ErrSessionChanged, err)
		} else {
			err = ErrSessionChanged
		}
		_ = c.fail(&run, err)
		return
	}
	oneShot := sessiontask.IsBGI(input.Kind)
	if oneShot {
		input.Arguments, err = sessiontask.Arguments(input.Kind, filepath.Dir(input.ExecutablePath), input.OneDragonName, input.GroupNames, c.pendingGroups)
		if err == nil { err = validateArguments(input.Arguments) }
		if err != nil { _ = c.fail(&run, fmt.Errorf("%w: %v", ErrInvalidTemplate, err)); return }
	}
	launch, err := c.scheduler.Launch(ctx, LaunchSpec{TaskPath: run.TaskPath, SessionID: session.ID, OneShot: oneShot,
		UserID: sid, ExecutablePath: input.ExecutablePath, Arguments: input.Arguments,
		WorkingDirectory: input.WorkingDirectory, BeforeRun: func() error {
			if boundActionID != "" || oneShot {
				if err := ctx.Err(); err != nil {
					return err
				}
				if !c.Enabled() || !StrongCredentialsConfigured() {
					return ErrDisabled
				}
				if _, err := c.enabledTemplate(run.ActionID); err != nil {
					return err
				}
				if err := c.verifyProfile(ctx, profile, boundActionID); err != nil {
					return err
				}
			}
			previousLaunchRequestedAt := run.LaunchRequestedAt
			now = c.now()
			run.LaunchRequestedAt = &now
			if err := c.setStatus(&run, RunLaunching); err != nil {
				run.LaunchRequestedAt = previousLaunchRequestedAt
				return err
			}
			return nil
		}})
	if launch.TaskPath == "" {
		launch.TaskPath = run.TaskPath
	}
	if launch.SessionID == 0 {
		launch.SessionID = run.SessionID
	}
	run.TaskPath, run.InstanceGUID = launch.TaskPath, launch.InstanceGUID
	if err == nil && !(oneShot && launch.Completed) && (strings.TrimSpace(launch.InstanceGUID) == "" || launch.EnginePID == 0) {
		err = ErrLaunchUnconfirmed
	}
	if cancelErr := ctx.Err(); sessionOwned && cancelErr != nil && !errors.Is(err, cancelErr) {
		err = errors.Join(err, cancelErr)
	}
	if err != nil {
		c.recordLaunchFailure(&run, launch, err)
		return
	}
	run.Status = RunLaunched
	run.ErrorCode, run.ErrorMessage = "", ""
	now = c.now()
	run.CompletedAt = &now
	if saveErr := c.store.SaveRun(&run); saveErr != nil {
		err = fmt.Errorf("%w: persist confirmed launch: %w: %w", ErrLaunchUnconfirmed, ErrStatePersistence, saveErr)
	}
	// A profile can disconnect while SaveRun is blocked. Confirmation commits
	// the launch to the caller only if its bound context is still live here.
	if cancelErr := ctx.Err(); sessionOwned && cancelErr != nil {
		c.recordLaunchFailure(&run, launch, errors.Join(cancelErr, err))
		return
	}
	if err != nil {
		if sessionOwned {
			c.recordLaunchFailure(&run, launch, err)
		} else {
			_ = c.unconfirmed(&run, err)
		}
		return
	}
	if autoLog.Sugar != nil {
		autoLog.Sugar.Infof("[SessionActions] run=%s action=%s profile=%s operator=%q session=%d status=%s", run.ID, run.ActionID, run.ProfileID, run.Operator, run.SessionID, run.Status)
	}
	if launch.Completed {
		// The command already exited. Retire tracking once the idle task is removed.
		if deleted, err := c.scheduler.DeleteTaskIfIdle(ctx, launch.TaskPath); deleted && err == nil {
			_ = c.store.RetireTaskTracking(run.ID, c.now())
		}
		return
	}
	if sessionOwned {
		cancel() // release the startup timeout; the session owns the confirmed instance
		c.watchBoundLaunch(parent, &run, launch)
	}
}

// Keep only still-active bound launches attached to their session. Idle-only
// deletion on natural completion never stops a task. On cancellation, stop the
// captured instance, not whichever session or action the profile now points to.
func (c *Coordinator) watchBoundLaunch(parent context.Context, run *models.SessionActionRun, launch ScheduledLaunch) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-parent.Done():
			ctx, cancel := context.WithTimeout(context.Background(), launchCleanupTimeout)
			cleaned, err := cleanupScheduledLaunch(ctx, c.scheduler, launch)
			cancel()
			if err != nil || !cleaned {
				_ = c.unconfirmed(run, withLaunchCleanupResult(parent.Err(), cleaned, err))
			}
			return
		case <-ticker.C:
			ctx, cancel := context.WithTimeout(parent, launchCleanupTimeout)
			deleted, err := c.scheduler.DeleteTaskIfIdle(ctx, launch.TaskPath)
			cancel()
			if err == nil && deleted {
				return
			}
		}
	}
}

func (c *Coordinator) recordLaunchFailure(run *models.SessionActionRun, launch ScheduledLaunch, cause error) {
	if errors.Is(cause, ErrSchedulerRequestNotSubmitted) {
		_ = c.fail(run, cause)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), launchCleanupTimeout)
	defer cancel()
	cleaned, err := cleanupScheduledLaunch(ctx, c.scheduler, launch)
	cause = withLaunchCleanupResult(cause, cleaned, err)
	// An adapter interrupted after BeforeRun might already have run a short-
	// lived task. An idle delete now does not turn that into a known rejection.
	interrupted := errors.Is(cause, ErrSchedulerClosed) || errors.Is(cause, context.Canceled) || errors.Is(cause, context.DeadlineExceeded)
	unknownAfterSubmit := run.Status == RunLaunching && interrupted && !errors.Is(cause, ErrLaunchFailed) && !errors.Is(cause, ErrSessionChanged)
	if errors.Is(cause, ErrLaunchUnconfirmed) || launch.InstanceGUID != "" || unknownAfterSubmit {
		_ = c.unconfirmed(run, cause)
	} else {
		_ = c.fail(run, cause)
	}
}

func (c *Coordinator) findSession(ctx context.Context, sid string) (SessionInfo, error) {
	sessions, err := c.sessions.ListSessions(ctx)
	if err != nil {
		return SessionInfo{}, err
	}
	return SelectSessionBySID(sessions, sid, ^uint32(0)).Unique()
}

func (c *Coordinator) waitForSession(ctx context.Context, sid string) (SessionInfo, error) {
	deadline := c.now().Add(c.wait)
	for {
		session, err := c.findSession(ctx, sid)
		if err == nil || !errors.Is(err, ErrNoSession) {
			return session, err
		}
		if !c.now().Before(deadline) {
			return SessionInfo{}, ErrNoSession
		}
		select {
		case <-ctx.Done():
			return SessionInfo{}, ctx.Err()
		case <-time.After(c.poll):
		}
	}
}

func (c *Coordinator) setStatus(run *models.SessionActionRun, status string) error {
	previous := run.Status
	run.Status = status
	if err := c.store.SaveRun(run); err != nil {
		run.Status = previous
		// 保留底层数据库错误，调用方才能定位具体失败原因。
		return fmt.Errorf("%w: %w", ErrStatePersistence, err)
	}
	return nil
}

func (c *Coordinator) persistenceFailure(run *models.SessionActionRun) {
	_ = c.fail(run, ErrStatePersistence)
}

func (c *Coordinator) fail(run *models.SessionActionRun, err error) error {
	run.Status, run.ErrorCode, run.ErrorMessage = RunFailed, errorCode(err), safeError(err)
	now := c.now()
	run.CompletedAt = &now
	saveErr := c.store.SaveRun(run)
	if autoLog.Sugar != nil {
		if saveErr != nil {
			autoLog.Sugar.Errorf("[SessionActions] run=%s action=%s profile=%s operator=%q session=%d status_persistence=failed cause=%v save=%v", run.ID, run.ActionID, run.ProfileID, run.Operator, run.SessionID, err, saveErr)
		} else {
			autoLog.Sugar.Warnf("[SessionActions] run=%s action=%s profile=%s operator=%q session=%d status=%s code=%s", run.ID, run.ActionID, run.ProfileID, run.Operator, run.SessionID, run.Status, run.ErrorCode)
		}
	}
	if saveErr != nil {
		// 异步执行没有 HTTP 返回通道，返回值仍保留原始业务错误和持久化错误。
		return fmt.Errorf("%w: persist run state: %w", err, saveErr)
	}
	return nil
}

func (c *Coordinator) unconfirmed(run *models.SessionActionRun, err error) error {
	run.Status, run.ErrorCode, run.ErrorMessage = RunLaunchUnconfirmed, "LAUNCH_UNCONFIRMED", safeError(err)
	now := c.now()
	run.CompletedAt = &now
	saveErr := c.store.SaveRun(run)
	if autoLog.Sugar != nil {
		if saveErr != nil {
			autoLog.Sugar.Errorf("[SessionActions] run=%s action=%s profile=%s operator=%q session=%d status_persistence=failed cause=%v save=%v", run.ID, run.ActionID, run.ProfileID, run.Operator, run.SessionID, err, saveErr)
		} else {
			autoLog.Sugar.Warnf("[SessionActions] run=%s action=%s profile=%s operator=%q session=%d status=%s code=%s", run.ID, run.ActionID, run.ProfileID, run.Operator, run.SessionID, run.Status, run.ErrorCode)
		}
	}
	if saveErr != nil {
		return fmt.Errorf("%w: persist run state: %w", err, saveErr)
	}
	return nil
}

func safeError(err error) string {
	if err == nil {
		return ""
	}
	message := err.Error()
	if len(message) > 512 {
		message = message[:512]
	}
	return message
}
