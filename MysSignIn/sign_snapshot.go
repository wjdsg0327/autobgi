package MysSignIn

import (
	"errors"
	"os"

	"auto-bgi/genshin/mysaccount"
	"gopkg.in/yaml.v3"
)

// prepareSignSnapshot 把执行器写入隔离到临时配置，账户参与设置只由账户服务修改。
func (m *Manager) prepareSignSnapshot(id string) (accountRecord, func() error, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	record, root, mapping, err := m.readAccount(id)
	if err != nil {
		return accountRecord{}, nil, err
	}
	// Python 快照会强制开启国服签到配置，国际服始终走独立的 Go 签到服务。
	if record.Platform != mysaccount.PlatformCN {
		return accountRecord{}, nil, errors.New("国服签到执行器不接受国际服账户")
	}
	setBool(mapping, "enable", true)
	raw, err := yaml.Marshal(root)
	if err != nil {
		return accountRecord{}, nil, err
	}
	file, err := os.CreateTemp(m.accountsDir, ".sign-run-*.tmp")
	if err != nil {
		return accountRecord{}, nil, err
	}
	path := file.Name()
	_, writeErr := file.Write(raw)
	closeErr := file.Close()
	if writeErr != nil || closeErr != nil {
		_ = os.Remove(path)
		if writeErr != nil {
			return accountRecord{}, nil, writeErr
		}
		return accountRecord{}, nil, closeErr
	}
	record.ConfigPath = path
	// 回写保留工具更新的凭据和设备信息，恢复最新参与开关及账户元信息。
	finish := func() error {
		defer os.Remove(path)
		m.mu.Lock()
		defer m.mu.Unlock()
		current, _, currentMap, err := m.readAccount(id)
		if err != nil {
			return err
		}
		_, nextRoot, nextMap, err := m.readAccountFile(path)
		if err != nil {
			return err
		}
		setBool(nextMap, "enable", current.Enabled)
		*ensureMap(nextMap, "abgi") = *mapValue(currentMap, "abgi")
		return m.writeAccount(current.ConfigPath, nextRoot)
	}
	return record, finish, nil
}
