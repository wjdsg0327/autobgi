package models

import (
	"auto-bgi/config"
	"auto-bgi/warehouse"
	"errors"
	"fmt"
	_ "github.com/jinzhu/gorm/dialects/sqlite"
	"gorm.io/driver/sqlite" // 显式别名，避免冲突
	"gorm.io/gorm"          // 显式别名，避免本地包名冲突
	"gorm.io/gorm/logger"
)

var DB *gorm.DB

func InitDB() error {

	//newLogger := logger.New(
	//	log.New(os.Stdout, "\r\n", log.LstdFlags), // 输出到控制台
	//	logger.Config{
	//		SlowThreshold: time.Second, // 慢 SQL 阈值
	//		LogLevel:      logger.Info, // 输出 Info 级别（会打印所有 SQL）
	//		Colorful:      true,        // 彩色输出
	//	},
	//)

	var err error
	DB, err = gorm.Open(sqlite.Open("./archive.db"), &gorm.Config{
		//Logger: newLogger, // !!! 把 logger 加进去
		//Logger: logger.Default.LogMode(logger.Error),
		Logger: logger.Default.LogMode(logger.Silent), // 不打印任何日志
	})
	////逻辑
	//DB.Migrator().DropIndex(&MoraleRecord{}, "idx_MoraleRecord_time")

	if err != nil {
		return fmt.Errorf("打开数据库失败: %v", err)
	}
	// SQLite 使用单连接避免 Go 进程内多连接并发写入导致 database is locked。
	sqlDB, err := DB.DB()
	if err != nil {
		return fmt.Errorf("获取数据库连接失败: %v", err)
	}
	sqlDB.SetMaxOpenConns(1)
	sqlDB.SetMaxIdleConns(1)
	// 启用 WAL、设置忙等待并使用 NORMAL 同步模式，降低 SQLite 并发访问冲突。
	if err := DB.Exec(`PRAGMA journal_mode=WAL;`).Error; err != nil {
		return fmt.Errorf("设置 SQLite WAL 日志模式失败: %v", err)
	}
	if err := DB.Exec(`PRAGMA busy_timeout=5000;`).Error; err != nil {
		return fmt.Errorf("设置 SQLite 忙等待超时失败: %v", err)
	}
	if err := DB.Exec(`PRAGMA synchronous=NORMAL;`).Error; err != nil {
		return fmt.Errorf("设置 SQLite 同步模式失败: %v", err)
	}
	// 自动迁移模式
	err2 := DB.AutoMigrate(
		&ArchiveRecords{},
		&AutoBgiConfig{},
		&TaskCron{},
		&BackpackStatistics{},
		&BagStatisticsViewPreference{},
		&CookingProgressPlan{}, // 按用户与扫描账户隔离保存料理目标、补录和估算参数。
		&MoraleRecord{},
		&BackpackRecord{},
		&HomeFavoriteMenu{},
		&LogAutomationRule{},
		&LogAutomationKeyword{},
		&LogAutomationAction{},
		&AutomationRule{}, // 自动化管理流程定义。
		&AutomationRun{},  // 自动化管理流程运行记录。
		&Skill{},
		&SkillRunLog{},
		&ScriptEntry{},     // 自动创建或更新脚本管理数据表。
		&ScriptQueue{},     // 自动创建或更新脚本队列表。
		&ScriptQueueItem{}, // 自动创建或更新脚本队列项表。
		&MysCharacterPanelCache{},
		&CharacterCultivationRemoteCache{}, // 自动创建角色培养远程数据缓存表。
		&CharacterPlan{},
		&CharacterPlanSyncRecord{},    // 保存培养计划同步备份及可核对的恢复记录。
		&CharacterScriptEditorState{}, // 可视化脚本填写独立记住角色目标，不依赖旧计划与库存。
		&UserHotKeyShortcut{},
		&RedBloodRecord{},
		&GachaAccount{},
		&GachaRecord{},
		&ScriptGroupCollection{},
		&ScriptGroupCollectionMember{},
		&ScriptGroupPreference{},
		&ScriptGroupWorkspaceSetting{},
		&ScriptGroupRuntime{},
		&AbgiTeamConnection{},
		&MysSignRunBatch{},
		&MysSignRunLog{},
	)
	if err2 != nil {
		return fmt.Errorf("failed to migrate database: %v", err2)
	}
	// 启动时也清理已有的超额记录，包括此后不再运行的流程。
	if err := pruneAutomationRuns(DB); err != nil {
		return fmt.Errorf("清理自动化流程历史运行记录失败: %w", err)
	}
	// Keep a literal wall-clock value for gacha display. Older rows only have
	// wish_time, so backfill without converting time zones. SQLite stores the
	// existing time.Time value as text and the first 19 characters are stable.
	if err := DB.Exec(`UPDATE genshin_gacha_records
		SET wish_time_text = replace(substr(CAST(wish_time AS TEXT), 1, 19), 'T', ' ')
		WHERE wish_time_text IS NULL OR wish_time_text = ''`).Error; err != nil {
		return fmt.Errorf("failed to backfill gacha wish time: %v", err)
	}
	if err := DB.Exec(`UPDATE genshin_gacha_records SET count = 1 WHERE count IS NULL OR count < 1`).Error; err != nil {
		return fmt.Errorf("failed to backfill gacha count: %v", err)
	}
	if err := ensureGachaTextQueryIndex(); err != nil {
		return fmt.Errorf("failed to migrate gacha text query index: %v", err)
	}
	// 数据库初始化完成后，把 autoBgi_config 的读写方法注册给背包缓存层。
	// config 包不直接导入 models，从而避免 Go 包循环依赖。
	config.RegisterBagInfoCacheStore(func(key string) (string, error) {
		value, err := GetAutoBgiValue(key)
		// 数据库中还没有“背包统计”记录属于正常的首次缓存未命中。
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", nil
		}
		return value, err
	}, UpdateAutoBgiValue)
	// 仓库 commit 页面同样复用 autoBgi_config 存缓存，避免频繁请求远程仓库。
	warehouse.RegisterGitCommitCacheStore(func(key string) (string, error) {
		value, err := GetAutoBgiValue(key)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", nil
		}
		return value, err
	}, UpdateAutoBgiValue)
	return nil
}

func ensureGachaTextQueryIndex() error {
	type indexColumn struct {
		SeqNo int    `gorm:"column:seqno"`
		Name  string `gorm:"column:name"`
	}
	var columns []indexColumn
	if err := DB.Raw(`PRAGMA index_info('idx_gacha_record_text_query')`).Scan(&columns).Error; err != nil {
		return err
	}
	expected := []string{"uid", "gacha_type", "wish_time_text"}
	matches := len(columns) == len(expected)
	if matches {
		for i := range expected {
			if columns[i].Name != expected[i] {
				matches = false
				break
			}
		}
	}
	if matches {
		return nil
	}
	if err := DB.Exec(`DROP INDEX IF EXISTS idx_gacha_record_text_query`).Error; err != nil {
		return err
	}
	return DB.Exec(`CREATE INDEX idx_gacha_record_text_query ON genshin_gacha_records(uid, gacha_type, wish_time_text)`).Error
}
