package workflow

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"auto-bgi/genshin/internal/userpath"
)

// GroupCounts 记录按配置顺序列出的脚本与路线条数，供画布展示。
type GroupCounts struct {
	ScriptCount int `json:"scriptCount"`
	RouteCount  int `json:"routeCount"`
}

// GroupNames 按 BetterGI 的文件定位规则列出配置组，保留子目录与同名文件的区别。
func GroupNames(bgiRoot string) ([]string, error) {
	// 调度等只使用名称的入口无须打开每个文件。
	names, _, err := GroupCatalog(bgiRoot, false)
	return names, err
}

// GroupCatalog 在同一次目录遍历中列出组名，按需读取编排节点的项目数量。
func GroupCatalog(bgiRoot string, includeCounts bool) ([]string, map[string]GroupCounts, error) {
	// 先解析根目录，以支持将整个 ScriptGroup 目录链接至其他存储位置的安装。
	userRoot, err := userpath.Resolve(bgiRoot)
	if err != nil {
		return nil, nil, err
	}
	root, err := filepath.EvalSymlinks(filepath.Join(userRoot, "ScriptGroup"))
	if err != nil {
		return nil, nil, err
	}
	var names []string
	counts := make(map[string]GroupCounts)
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		// 按相对文件名绑定，只去掉最后一个扩展名，避免截断名称或目录中的“.json”。
		ext := filepath.Ext(entry.Name())
		if entry.IsDir() || !strings.EqualFold(ext, ".json") {
			return nil
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		name := strings.TrimSuffix(relative, ext)
		names = append(names, name)
		// 损坏或无法读取的组仍可在画布定位，缺少统计值表示未知。
		if includeCounts {
			if count, ok := readGroupCounts(path); ok {
				counts[name] = count
			}
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	return names, counts, nil
}

// readGroupCounts 仅读取项目类型，忽略脚本参数、运行次数及启用状态。
func readGroupCounts(path string) (GroupCounts, bool) {
	var counts GroupCounts
	data, err := os.ReadFile(path)
	if err != nil {
		return counts, false
	}
	// 兼容带 UTF-8 BOM 的原生文件；空项目数组是有效的零计数。
	var group *struct {
		Projects []struct {
			Type string `json:"type"`
		} `json:"projects"`
	}
	if err := json.Unmarshal(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf}), &group); err != nil || group == nil {
		return counts, false
	}
	// 一个项目占一个位置，重复脚本单独计数，Shell 和其他类型不计入。
	for _, project := range group.Projects {
		switch strings.ToLower(project.Type) {
		case "javascript", "keymouse":
			counts.ScriptCount++
		case "pathing":
			counts.RouteCount++
		}
	}
	return counts, true
}
