package workflow

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"auto-bgi/genshin/internal/userpath"
)

// ErrInUse 与 ErrChanged 供接口层区分共享引用和过期内容，均不会删除磁盘文件。
var (
	ErrInUse   = errors.New("配置组仍被一条龙引用")
	ErrChanged = errors.New("配置组已发生变化，请重新加载")
	ErrName    = errors.New("配置组名称无效")
)

// BuiltInTasks 按 BetterGI 的原生识别顺序返回内置任务；这些名字不绑定同名组文件。
func BuiltInTasks() []string {
	return []string{
		"领取邮件", "合成树脂", "自动秘境", "自动首领讨伐", "自动幽境危战", "自动地脉花", "领取每日奖励", "领取尘歌壶奖励",
	}
}

// HasGroup 仅查询 BetterGI 配置组目录内可用的文件，用于提交时复核新引用。
func HasGroup(bgiRoot, name string) bool {
	if !localPath(name) {
		return false
	}
	target, err := userpath.Path(bgiRoot, "ScriptGroup", filepath.FromSlash(strings.ReplaceAll(name, "\\", "/"))+".json")
	if err != nil {
		return false
	}
	info, err := os.Stat(target)
	return err == nil && info.Mode().IsRegular()
}

// DeleteGroup 在删除文件入口前核对所有一条龙引用与版本。文件链接只删除入口本身。
func DeleteGroup(bgiRoot, name, revision string) error {
	MutationMu.Lock()
	defer MutationMu.Unlock()
	if !localPath(name) || strings.TrimSpace(bgiRoot) == "" {
		return ErrName
	}
	oneDragon, err := userpath.Path(bgiRoot, "OneDragon")
	if err != nil {
		return err
	}
	owners, err := groupReferences(oneDragon, name)
	if err != nil {
		return err
	}
	if len(owners) > 0 {
		return fmt.Errorf("%w：%s。请先从这些一条龙移除该组并保存", ErrInUse, strings.Join(owners, "、"))
	}
	// 支持已有的外置配置文件软链接，但解析父目录后只允许删除配置组目录内的入口。
	base, err := userpath.Path(bgiRoot, "ScriptGroup")
	if err != nil {
		return err
	}
	relative := filepath.FromSlash(strings.ReplaceAll(name, "\\", "/")) + ".json"
	root, err := os.OpenRoot(base)
	if err != nil {
		return err
	}
	defer root.Close()
	parent, err := root.OpenRoot(filepath.Dir(relative))
	if err != nil {
		return err
	}
	defer parent.Close()
	current, err := os.ReadFile(filepath.Join(base, relative))
	if err != nil {
		return err
	}
	if revision == "" || fmt.Sprintf("%x", sha256.Sum256(current)) != revision {
		return ErrChanged
	}
	return parent.Remove(filepath.Base(relative))
}

// groupReferences 扫描新版 ID 映射、旧版任务名键以及 Item2 保存任务名的配置。
func groupReferences(dir, group string) ([]string, error) {
	if slices.Contains(BuiltInTasks(), group) {
		return nil, nil
	}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	equalName := func(value string) bool {
		return strings.EqualFold(strings.ReplaceAll(value, "\\", "/"), strings.ReplaceAll(group, "\\", "/"))
	}
	var owners []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".json") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			return nil, fmt.Errorf("检查一条龙 %s 的引用失败：%w", entry.Name(), err)
		}
		var dragon struct {
			TaskDefinitions map[string]string
			TaskEnabledList map[string]json.RawMessage
		}
		// 损坏的 JSON 无法确认内容，返回文件名供用户先修复再删除配置组。
		if err := json.Unmarshal(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf}), &dragon); err != nil {
			return nil, fmt.Errorf("无法检查一条龙 %s 的配置组引用：%w", entry.Name(), err)
		}
		matched := false
		if len(dragon.TaskDefinitions) > 0 {
			for _, name := range dragon.TaskDefinitions {
				if equalName(name) {
					matched = true
					break
				}
			}
		} else {
			for key, value := range dragon.TaskEnabledList {
				var pair struct{ Item2 string }
				if (json.Unmarshal(value, &pair) == nil && equalName(pair.Item2)) || equalName(key) {
					matched = true
					break
				}
			}
		}
		if matched {
			owners = append(owners, strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name())))
		}
	}
	return owners, nil
}
