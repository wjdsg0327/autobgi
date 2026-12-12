package SessionActions

import (
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"auto-bgi/models"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Store struct {
	db *gorm.DB
	mu sync.Mutex
}

func NewStore(db *gorm.DB) *Store { return &Store{db: db} }

func (s *Store) Migrate() error {
	if s == nil || s.db == nil {
		return errors.New("session action database is not initialized")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.AutoMigrate(&models.SessionActionTemplate{}, &models.SessionActionRun{})
}

func (s *Store) CreateTemplate(input TemplateInput) (TemplateView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	args, _ := json.Marshal(input.Arguments)
	groups, _ := json.Marshal(input.GroupNames)
	now := time.Now()
	enabled := true
	if input.Enabled != nil {
		enabled = *input.Enabled
	}
	model := models.SessionActionTemplate{
		ID: uuid.NewString(), Name: input.Name, Description: input.Description,
		Kind: input.Kind, OneDragonName: input.OneDragonName, GroupNamesJSON: string(groups),
		ExecutablePath: input.ExecutablePath, ArgumentsJSON: string(args),
		WorkingDirectory: input.WorkingDirectory, Enabled: enabled,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := s.db.Create(&model).Error; err != nil {
		return TemplateView{}, fmt.Errorf("create session action template: %w", err)
	}
	return templateView(model)
}

func (s *Store) UpdateTemplate(id string, input TemplateInput) (TemplateView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var model models.SessionActionTemplate
	if err := s.db.First(&model, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return TemplateView{}, ErrTemplateNotFound
		}
		return TemplateView{}, err
	}
	args, _ := json.Marshal(input.Arguments)
	groups, _ := json.Marshal(input.GroupNames)
	model.Kind, model.OneDragonName, model.GroupNamesJSON = input.Kind, input.OneDragonName, string(groups)
	model.Name = input.Name
	model.Description = input.Description
	model.ExecutablePath = input.ExecutablePath
	model.ArgumentsJSON = string(args)
	model.WorkingDirectory = input.WorkingDirectory
	if input.Enabled != nil {
		model.Enabled = *input.Enabled
	}
	if err := s.db.Save(&model).Error; err != nil {
		return TemplateView{}, fmt.Errorf("update session action template: %w", err)
	}
	return templateView(model)
}

func (s *Store) DeleteTemplate(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	result := s.db.Delete(&models.SessionActionTemplate{}, "id = ?", id)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrTemplateNotFound
	}
	return nil
}

func (s *Store) GetTemplate(id string) (TemplateView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var model models.SessionActionTemplate
	if err := s.db.First(&model, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return TemplateView{}, ErrTemplateNotFound
		}
		return TemplateView{}, err
	}
	return templateView(model)
}

func (s *Store) ListTemplates(enabledOnly bool) ([]TemplateView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var rows []models.SessionActionTemplate
	query := s.db.Order("lower(name), id")
	if enabledOnly {
		query = query.Where("enabled = ?", true)
	}
	if err := query.Find(&rows).Error; err != nil {
		return nil, err
	}
	result := make([]TemplateView, 0, len(rows))
	for _, row := range rows {
		view, err := templateView(row)
		if err != nil {
			return nil, err
		}
		result = append(result, view)
	}
	return result, nil
}

func templateView(model models.SessionActionTemplate) (TemplateView, error) {
	var args []string
	if err := json.Unmarshal([]byte(model.ArgumentsJSON), &args); err != nil {
		return TemplateView{}, fmt.Errorf("decode template arguments: %w", err)
	}
	if args == nil {
		args = []string{}
	}
	var groups []string
	if model.GroupNamesJSON != "" {
		if err := json.Unmarshal([]byte(model.GroupNamesJSON), &groups); err != nil { return TemplateView{}, fmt.Errorf("decode template group names: %w", err) }
	}
	if model.Kind == "" { model.Kind = KindCustom }
	return TemplateView{
		ID: model.ID, Name: model.Name, Description: model.Description,
		Kind: model.Kind, OneDragonName: model.OneDragonName, GroupNames: groups,
		ExecutablePath: model.ExecutablePath, Arguments: args,
		WorkingDirectory: model.WorkingDirectory, Enabled: model.Enabled,
		CreatedAt: model.CreatedAt, UpdatedAt: model.UpdatedAt,
	}, nil
}

func (s *Store) CreateRun(run *models.SessionActionRun) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.Create(run).Error
}

func (s *Store) SaveRun(run *models.SessionActionRun) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.Save(run).Error
}

func (s *Store) GetRun(id string) (RunView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var run models.SessionActionRun
	if err := s.db.First(&run, "id = ?", id).Error; err != nil {
		return RunView{}, err
	}
	return runView(run), nil
}

func (s *Store) GetRunModel(id string) (models.SessionActionRun, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var run models.SessionActionRun
	err := s.db.First(&run, "id = ?", id).Error
	return run, err
}

func (s *Store) ListRuns(limit, offset int) ([]RunView, int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var total int64
	if err := s.db.Model(&models.SessionActionRun{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []models.SessionActionRun
	if err := s.db.Order("created_at desc, id desc").Limit(limit).Offset(offset).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	result := make([]RunView, 0, len(rows))
	for _, row := range rows {
		result = append(result, runView(row))
	}
	return result, total, nil
}

func (s *Store) FindPotentiallyActive(profileID, actionID string) ([]models.SessionActionRun, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var rows []models.SessionActionRun
	statuses := []string{RunQueued, RunStartingProfile, RunWaitingForSession, RunRegistering, RunLaunching, RunLaunched, RunLaunchUnconfirmed}
	err := s.db.Where("profile_id = ? AND action_id = ? AND status IN ?", profileID, actionID, statuses).
		Where("task_retired_at IS NULL").
		Order("created_at desc").Find(&rows).Error
	return rows, err
}

func (s *Store) RetireTaskTracking(id string, retiredAt time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	result := s.db.Model(&models.SessionActionRun{}).
		Where("id = ? AND status IN ? AND task_retired_at IS NULL", id, []string{RunLaunched, RunLaunchUnconfirmed}).
		Update("task_retired_at", retiredAt)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrStatePersistence
	}
	return nil
}

func (s *Store) RecoverInterrupted() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	// 两类中断状态必须在同一个事务中恢复，避免服务重启后只更新一半状态。
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&models.SessionActionRun{}).
			Where("status IN ?", []string{RunQueued, RunStartingProfile, RunWaitingForSession, RunRegistering}).
			Updates(map[string]any{"status": RunFailed, "error_code": "PROCESS_RESTARTED", "error_message": "ABGI restarted before launch", "completed_at": now}).Error; err != nil {
			return fmt.Errorf("recover pre-launch session actions: %w", err)
		}
		if err := tx.Model(&models.SessionActionRun{}).
			Where("status = ?", RunLaunching).
			Updates(map[string]any{"status": RunLaunchUnconfirmed, "error_code": "PROCESS_RESTARTED", "error_message": "ABGI restarted while confirming launch", "completed_at": now}).Error; err != nil {
			return fmt.Errorf("recover launching session actions: %w", err)
		}
		return nil
	})
}

func runView(run models.SessionActionRun) RunView {
	return RunView{
		ID: run.ID, ActionID: run.ActionID, ActionName: run.ActionName,
		ProfileID: run.ProfileID, ProfileName: run.ProfileName,
		TargetAccount: run.TargetAccount, Operator: run.Operator,
		SessionID: run.SessionID, Status: run.Status,
		ErrorCode: run.ErrorCode,
		CreatedAt: run.CreatedAt, UpdatedAt: run.UpdatedAt,
		ProfileStartedAt: run.ProfileStartedAt, SessionDiscoveredAt: run.SessionDiscoveredAt,
		LaunchRequestedAt: run.LaunchRequestedAt, CompletedAt: run.CompletedAt,
	}
}

func errorCode(err error) string {
	switch {
	case errors.Is(err, ErrDisabled):
		return "SESSION_ACTIONS_DISABLED"
	case errors.Is(err, ErrInvalidTemplate):
		return "INVALID_ACTION_TEMPLATE"
	case errors.Is(err, ErrTemplateNotFound):
		return "ACTION_NOT_FOUND"
	case errors.Is(err, ErrProfileNotFound):
		return "PROFILE_NOT_FOUND"
	case errors.Is(err, ErrNoSession):
		return "SESSION_NOT_FOUND"
	case errors.Is(err, ErrAmbiguousSession):
		return "AMBIGUOUS_RDP_SESSION"
	case errors.Is(err, ErrConsoleSession):
		return "CONSOLE_SESSION_REJECTED"
	case errors.Is(err, ErrSessionChanged):
		return "SESSION_CHANGED"
	case errors.Is(err, ErrAlreadyRunning):
		return "ACTION_ALREADY_RUNNING"
	case errors.Is(err, ErrLaunchUnconfirmed):
		return "LAUNCH_UNCONFIRMED"
	case errors.Is(err, ErrStatePersistence):
		return "STATE_PERSISTENCE_FAILED"
	case errors.Is(err, ErrSchedulerUnavailable):
		return "TASK_SCHEDULER_UNAVAILABLE"
	case errors.Is(err, ErrLaunchFailed):
		return "LAUNCH_FAILED"
	default:
		return "LAUNCH_FAILED"
	}
}
