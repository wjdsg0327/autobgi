package SessionActions

import (
	"context"
	"errors"
	"time"
)

const (
	RunQueued            = "queued"
	RunStartingProfile   = "starting_profile"
	RunWaitingForSession = "waiting_for_session"
	RunRegistering       = "registering"
	RunLaunching         = "launching"
	RunLaunched          = "launched"
	RunLaunchUnconfirmed = "launch_unconfirmed"
	RunFailed            = "failed"
)

var (
	ErrDisabled          = errors.New("session actions are disabled")
	ErrInvalidTemplate   = errors.New("invalid session action template")
	ErrTemplateNotFound  = errors.New("session action template not found")
	ErrProfileNotFound   = errors.New("RDP profile not found")
	ErrNoSession         = errors.New("no matching RDP session")
	ErrAmbiguousSession  = errors.New("multiple matching RDP sessions")
	ErrConsoleSession    = errors.New("the account is using a console session")
	ErrSessionChanged    = errors.New("the target RDP session changed")
	ErrAlreadyRunning    = errors.New("session action is already running")
	ErrLaunchUnconfirmed = errors.New("task launch could not be confirmed")
	ErrStatePersistence  = errors.New("session action state could not be persisted")
)

// Custom templates use administrator-defined argv; BetterGI tasks store named targets instead.
const KindCustom = "custom"

type TemplateInput struct {
	Name             string   `json:"name"`
	Description      string   `json:"description"`
	Kind             string   `json:"kind"`
	ExecutablePath   string   `json:"executablePath"`
	Arguments        []string `json:"arguments"`
	OneDragonName    string   `json:"oneDragonName,omitempty"`
	GroupNames       []string `json:"groupNames,omitempty"`
	WorkingDirectory string   `json:"workingDirectory"`
	Enabled          *bool    `json:"enabled"`
}

type TemplateView struct {
	ID               string    `json:"id"`
	Name             string    `json:"name"`
	Description      string    `json:"description"`
	Kind             string    `json:"kind"`
	ExecutablePath   string    `json:"executablePath"`
	Arguments        []string  `json:"arguments"`
	OneDragonName    string    `json:"oneDragonName,omitempty"`
	GroupNames       []string  `json:"groupNames,omitempty"`
	WorkingDirectory string    `json:"workingDirectory"`
	Enabled          bool      `json:"enabled"`
	CreatedAt        time.Time `json:"createdAt"`
	UpdatedAt        time.Time `json:"updatedAt"`
}

// CatalogItem intentionally excludes the local executable, working directory and raw arguments.
type CatalogItem struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Kind string `json:"kind"`
	OneDragonName string `json:"oneDragonName,omitempty"`
	GroupNames []string `json:"groupNames,omitempty"`
}

type RunView struct {
	ID                  string     `json:"id"`
	ActionID            string     `json:"actionId"`
	ActionName          string     `json:"actionName"`
	ProfileID           string     `json:"profileId"`
	ProfileName         string     `json:"profileName"`
	TargetAccount       string     `json:"targetAccount"`
	Operator            string     `json:"operator"`
	SessionID           uint32     `json:"sessionId"`
	Status              string     `json:"status"`
	ErrorCode           string     `json:"errorCode,omitempty"`
	CreatedAt           time.Time  `json:"createdAt"`
	UpdatedAt           time.Time  `json:"updatedAt"`
	ProfileStartedAt    *time.Time `json:"profileStartedAt,omitempty"`
	SessionDiscoveredAt *time.Time `json:"sessionDiscoveredAt,omitempty"`
	LaunchRequestedAt   *time.Time `json:"launchRequestedAt,omitempty"`
	CompletedAt         *time.Time `json:"completedAt,omitempty"`
}

type ProfileIdentity struct {
	ID               string
	Name             string
	Username         string
	Domain           string
	SID              string
	SessionActionIDs []string
}

func (p ProfileIdentity) Account() string {
	if p.Domain == "" {
		return p.Username
	}
	return p.Domain + `\` + p.Username
}

type ProfileProvider interface {
	GetProfile(ctx context.Context, id string) (ProfileIdentity, error)
	StartProfile(ctx context.Context, id string) error
}

type SessionState string
type SessionProtocol string

const (
	SessionActive       SessionState    = "active"
	SessionDisconnected SessionState    = "disconnected"
	ProtocolRDP         SessionProtocol = "rdp"
	ProtocolConsole     SessionProtocol = "console"
)

type SessionInfo struct {
	ID       uint32
	Username string
	Domain   string
	SID      string
	State    SessionState
	Protocol SessionProtocol
}

type SessionProvider interface {
	ResolveAccountSID(ctx context.Context, domain, username string) (string, error)
	ListSessions(ctx context.Context) ([]SessionInfo, error)
}

type LaunchSpec struct {
	TaskPath         string
	SessionID        uint32
	UserID           string
	ExecutablePath   string
	Arguments        []string
	WorkingDirectory string
	BeforeRun        func() error
	OneShot          bool
}

type ScheduledLaunch struct {
	TaskPath     string
	InstanceGUID string
	EnginePID    uint32
	SessionID    uint32
	Active       bool
	Completed    bool // A short-lived command finished successfully before its process could be observed.
}

type LaunchCleanupScheduler interface {
	CleanupLaunch(ctx context.Context, launch ScheduledLaunch) (bool, error)
}

type CleanupResult struct {
	Examined int
	Deleted  int
}

type Scheduler interface {
	Launch(ctx context.Context, spec LaunchSpec) (ScheduledLaunch, error)
	IsTaskRunning(ctx context.Context, taskPath, instanceGUID string) (bool, error)
	DeleteTaskIfIdle(ctx context.Context, taskPath string) (bool, error)
	CleanupStale(ctx context.Context, before time.Time) (CleanupResult, error)
}

type FeatureConfig interface {
	SessionActionsEnabled() bool
	RDPEnabled() bool
	EmbeddedMode() bool
}
