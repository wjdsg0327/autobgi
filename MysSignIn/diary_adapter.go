package MysSignIn

import (
	"strings"

	"auto-bgi/genshin/mysaccount"
)

// DiaryJobs 提供账户服务拥有的后台任务状态，宿主适配器负责实际同步。
func (m *Manager) DiaryJobs() *mysaccount.DiaryJobs { return m.diaryJobs }

// StartDiaryJob 与账户删除共用锁，避免身份校验之后被删除的账户重新创建后台状态。
func (m *Manager) StartDiaryJob(selection mysaccount.Selection, source string, run func(func(mysaccount.DiaryResult)) mysaccount.DiaryResult) (mysaccount.DiaryJob, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if _, _, _, err := m.readAccount(selection.AccountID); err != nil {
		return mysaccount.DiaryJob{}, err
	}
	return m.diaryJobs.Start(selection, source, run)
}

// RecordDiaryAccountStatus 与删除共用账户锁，角色刷新迟到错误不能恢复已删账户状态。
func (m *Manager) RecordDiaryAccountStatus(id, status, message string) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if _, _, _, err := m.readAccount(id); err != nil {
		return
	}
	m.diaryJobs.RecordAccountStatus(id, status, message)
}

// DiaryAccounts 只枚举已开启摩拉更新且配置了 CK 的账户，签到开关和 SK 独立生效。
func (m *Manager) DiaryAccounts() ([]mysaccount.DiaryAccount, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	records, err := m.listRecords()
	if err != nil {
		return nil, err
	}
	accounts := make([]mysaccount.DiaryAccount, 0, len(records))
	for _, record := range records {
		if record.MoraleEnabled && strings.TrimSpace(record.Cookie) != "" {
			accounts = append(accounts, mysaccount.DiaryAccount{ID: record.ID, Name: record.Name})
		}
	}
	return accounts, nil
}

// CheckDiaryEnabled 每次读取该账户的持久化开关，供排队和翻页中的任务及时停止。
func (m *Manager) CheckDiaryEnabled(id string) error {
	m.mu.RLock()
	defer m.mu.RUnlock()
	record, _, _, err := m.readAccount(id)
	if err != nil {
		return err
	}
	if !record.MoraleEnabled {
		return mysaccount.ErrDiaryDisabled
	}
	return nil
}

// DiaryAccountForCookie 按游戏区服选择凭据所属平台，旧调用默认为国服。
func (m *Manager) DiaryAccountForCookie(cookie string, region ...string) (string, error) {
	platform := mysaccount.PlatformCN
	if len(region) > 0 && mysaccount.IsOverseasRegion(region[0]) {
		platform = mysaccount.PlatformOS
	}
	credentials, err := parsePlatformCookie(platform, cookie)
	if err != nil {
		return "", err
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	records, err := m.listRecords()
	if err != nil {
		return "", err
	}
	for _, record := range records {
		// 同一数字账号可同时存在于米游社和 HoYoLAB，只返回目标平台的账户。
		if record.Platform == platform && record.UID == credentials.UID {
			return record.ID, nil
		}
	}
	return "", nil
}
