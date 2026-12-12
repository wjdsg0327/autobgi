package abgiTeam

import (
	"context"
	"errors"
	"strings"

	"auto-bgi/models"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type ConnectionStore interface {
	List(context.Context) ([]models.AbgiTeamConnection, error)
	Get(context.Context, string) (models.AbgiTeamConnection, error)
	Create(context.Context, models.AbgiTeamConnection) (models.AbgiTeamConnection, error)
	Update(context.Context, models.AbgiTeamConnection) (models.AbgiTeamConnection, error)
	UpdateCheck(context.Context, models.AbgiTeamConnection) (models.AbgiTeamConnection, error) // 仅更新检测结果，保留用户维护的连接信息。
	Delete(context.Context, string) error
}

type GormStore struct {
	db *gorm.DB
}

func NewGormStore(db *gorm.DB) *GormStore {
	return &GormStore{db: db}
}

func (s *GormStore) List(ctx context.Context) ([]models.AbgiTeamConnection, error) {
	if s == nil || s.db == nil {
		return nil, ErrStoreUnavailable
	}
	var connections []models.AbgiTeamConnection
	if err := s.db.WithContext(ctx).Order("display_name COLLATE NOCASE ASC").Order("created_at ASC").Find(&connections).Error; err != nil {
		return nil, err
	}
	return connections, nil
}

func (s *GormStore) Get(ctx context.Context, id string) (models.AbgiTeamConnection, error) {
	if s == nil || s.db == nil {
		return models.AbgiTeamConnection{}, ErrStoreUnavailable
	}
	var connection models.AbgiTeamConnection
	err := s.db.WithContext(ctx).Where("id = ?", strings.TrimSpace(id)).First(&connection).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return models.AbgiTeamConnection{}, ErrConnectionNotFound
	}
	return connection, err
}

func (s *GormStore) Create(ctx context.Context, connection models.AbgiTeamConnection) (models.AbgiTeamConnection, error) {
	if s == nil || s.db == nil {
		return models.AbgiTeamConnection{}, ErrStoreUnavailable
	}
	// New connections are active by default. The public create endpoint does
	// not expose a disabled initial state; callers can disable after creation.
	connection.Enabled = true
	var count int64
	if err := s.db.WithContext(ctx).Model(&models.AbgiTeamConnection{}).
		Where("address = ?", connection.Address).Count(&count).Error; err != nil {
		return models.AbgiTeamConnection{}, err
	}
	if count > 0 {
		return models.AbgiTeamConnection{}, ErrConnectionConflict
	}
	if connection.ID == "" {
		connection.ID = uuid.NewString()
	}
	if err := s.db.WithContext(ctx).Create(&connection).Error; err != nil {
		if isUniqueConstraintError(err) {
			return models.AbgiTeamConnection{}, ErrConnectionConflict
		}
		return models.AbgiTeamConnection{}, err
	}
	return connection, nil
}

func (s *GormStore) Update(ctx context.Context, connection models.AbgiTeamConnection) (models.AbgiTeamConnection, error) {
	if s == nil || s.db == nil {
		return models.AbgiTeamConnection{}, ErrStoreUnavailable
	}
	var duplicateCount int64
	if err := s.db.WithContext(ctx).Model(&models.AbgiTeamConnection{}).
		Where("address = ? AND id <> ?", connection.Address, connection.ID).
		Count(&duplicateCount).Error; err != nil {
		return models.AbgiTeamConnection{}, err
	}
	if duplicateCount > 0 {
		return models.AbgiTeamConnection{}, ErrConnectionConflict
	}

	result := s.db.WithContext(ctx).Model(&models.AbgiTeamConnection{}).
		Where("id = ?", connection.ID).
		Updates(map[string]any{
			"display_name":       connection.DisplayName,
			"system_name":        connection.SystemName,
			"address":            connection.Address,
			"api_key_ciphertext": connection.APIKeyCiphertext,
			"enabled":            connection.Enabled,
			"connection_status":  connection.ConnectionStatus,
			"last_checked_at":    connection.LastCheckedAt,
		})
	if result.Error != nil {
		if isUniqueConstraintError(result.Error) {
			return models.AbgiTeamConnection{}, ErrConnectionConflict
		}
		return models.AbgiTeamConnection{}, result.Error
	}
	if result.RowsAffected == 0 {
		return models.AbgiTeamConnection{}, ErrConnectionNotFound
	}
	return s.Get(ctx, connection.ID)
}

func (s *GormStore) UpdateCheck(ctx context.Context, connection models.AbgiTeamConnection) (models.AbgiTeamConnection, error) { // 独立保存检测字段，防止旧检测覆盖改名。
	if s == nil || s.db == nil { // 确保存储已经初始化。
		return models.AbgiTeamConnection{}, ErrStoreUnavailable // 复用存储不可用错误。
	} // 结束存储状态检查。
	result := s.db.WithContext(ctx).Model(&models.AbgiTeamConnection{}).Where("id = ?", connection.ID).Updates(map[string]any{ // 按节点标识更新检测结果。
		"system_name":       connection.SystemName,       // 保存远端系统名称作为独立元数据。
		"connection_status": connection.ConnectionStatus, // 保存本次检测的连接状态。
		"last_checked_at":   connection.LastCheckedAt,    // 保存本次检测时间。
	}) // 仅提交以上字段，保留当前数据库中的名称、地址、密钥和启用状态。
	if result.Error != nil { // 检查数据库更新是否成功。
		return models.AbgiTeamConnection{}, result.Error // 将持久化错误交给调用方处理。
	} // 结束数据库错误检查。
	if result.RowsAffected == 0 { // 检测期间节点可能已经被删除。
		return models.AbgiTeamConnection{}, ErrConnectionNotFound // 避免恢复已经删除的节点。
	} // 结束节点存在性检查。
	return s.Get(ctx, connection.ID) // 返回最新连接，包含检测期间用户保存的新名称。
} // 结束检测结果持久化。

func (s *GormStore) Delete(ctx context.Context, id string) error {
	if s == nil || s.db == nil {
		return ErrStoreUnavailable
	}
	result := s.db.WithContext(ctx).Where("id = ?", strings.TrimSpace(id)).Delete(&models.AbgiTeamConnection{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrConnectionNotFound
	}
	return nil
}

func isUniqueConstraintError(err error) bool {
	if err == nil {
		return false
	}
	message := strings.ToLower(err.Error())
	return strings.Contains(message, "unique constraint") || strings.Contains(message, "duplicate key")
}
