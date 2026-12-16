package bgiStatus

import (
	"auto-bgi/bgipath"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"auto-bgi/config"
)

var (
	ErrOneDragonResumeNotSet       = errors.New("一条龙配置没有从此执行标记")
	ErrOneDragonSelectionEmpty     = errors.New("BetterGI 未选择一条龙配置")
	ErrOneDragonResumeTaskMissing  = fmt.Errorf("从此执行任务不存在: %w", ErrOneDragonInvalid)
	ErrOneDragonResumeTaskDisabled = fmt.Errorf("从此执行任务已禁用: %w", ErrOneDragonInvalid)
)

// OneDragonResumeTarget describes the one-shot start bookmark stored by BGI.
type OneDragonResumeTarget struct {
	ConfigName   string `json:"configName"`
	NextTaskID   string `json:"nextTaskId"`
	NextTaskName string `json:"nextTaskName"`
	TaskIndex    int    `json:"taskIndex"`
}

type betterGISelectionConfig struct {
	SelectedOneDragonFlowConfigName string `json:"selectedOneDragonFlowConfigName"`
}

// SelectedOneDragonConfigName reads BGI's currently selected one-dragon config.
func SelectedOneDragonConfigName() (string, error) {
	path := filepath.Join(bgipath.UserDirOrDefault(config.Cfg.BetterGIAddress), "config.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("读取 BetterGI 当前配置失败: %w", err)
	}

	var selection betterGISelectionConfig
	if err := json.Unmarshal(data, &selection); err != nil {
		return "", fmt.Errorf("解析 BetterGI 当前配置失败: %w", err)
	}

	name := strings.TrimSpace(selection.SelectedOneDragonFlowConfigName)
	if name == "" {
		return "", ErrOneDragonSelectionEmpty
	}
	return name, nil
}

// ResolveOneDragonResumeTarget resolves BGI's NextTaskId bookmark. When name
// is empty, BGI's currently selected one-dragon config is used.
func ResolveOneDragonResumeTarget(name string) (OneDragonResumeTarget, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		selected, err := SelectedOneDragonConfigName()
		if err != nil {
			return OneDragonResumeTarget{}, err
		}
		name = selected
	}

	result, _, err := readOneDragonConfig(name)
	if err != nil {
		return OneDragonResumeTarget{}, err
	}
	if result.Config.NextTaskID == "" {
		return OneDragonResumeTarget{}, fmt.Errorf("%w: %s", ErrOneDragonResumeNotSet, name)
	}

	for index, task := range result.Config.Tasks {
		if task.ID == result.Config.NextTaskID {
			if !task.Enabled {
				return OneDragonResumeTarget{}, ErrOneDragonResumeTaskDisabled
			}
			return OneDragonResumeTarget{
				ConfigName:   name,
				NextTaskID:   task.ID,
				NextTaskName: task.Name,
				TaskIndex:    index,
			}, nil
		}
	}

	return OneDragonResumeTarget{}, ErrOneDragonResumeTaskMissing
}
