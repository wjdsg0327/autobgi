// Package sessiontask describes BetterGI tasks without starting processes or opening an RDP session.
package sessiontask

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	OneDragon         = "bgiOneDragon"
	ContinueOneDragon = "bgiOneDragonContinue"
	Groups            = "bgiGroups"
)

// PendingGroups reads progress from the selected BetterGI installation at launch time.
type PendingGroups func(installDir, oneDragonName string) ([]string, error)

func IsBGI(kind string) bool { return kind == OneDragon || kind == ContinueOneDragon || kind == Groups }

// Names are data, never command-line switches or paths outside the configuration directory.
// Group names may include subdirectories, unlike one-dragon presets.
func validName(name string, allowSubdirectory bool) bool {
	if name == "" || strings.HasPrefix(name, "-") || utf8.RuneCountInString(name) > 255 || strings.ContainsAny(name, `:*?"<>|`) || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return false
	}
	parts := strings.Split(strings.ReplaceAll(name, `\`, "/"), "/")
	if !allowSubdirectory && (len(parts) != 1 || strings.EqualFold(filepath.Ext(name), ".json")) {
		return false
	}
	for _, p := range parts {
		if p == "" || strings.HasSuffix(p, ".") || strings.HasSuffix(p, " ") || !filepath.IsLocal(p) {
			return false
		}
	}
	return true
}

func NormalizeTargets(kind, name string, groups []string) (string, []string, error) {
	switch kind {
	case OneDragon, ContinueOneDragon:
		name = strings.TrimSpace(name)
		if !validName(name, false) {
			return "", nil, errors.New("请输入有效的一条龙名称，而不是路径或命令行参数")
		}
		return name, nil, nil
	case Groups:
		if len(groups) == 0 || len(groups) > 127 {
			return "", nil, errors.New("请选择 1 至 127 个配置组")
		}
		names := make([]string, 0, len(groups))
		seen := make(map[string]bool, len(groups))
		for _, group := range groups {
			group = strings.TrimSpace(group)
			if !validName(group, true) {
				return "", nil, errors.New("配置组必须是有效的组名或子目录中的组名")
			}
			key := strings.ToLower(strings.ReplaceAll(group, `\`, "/"))
			if !seen[key] {
				names = append(names, group)
				seen[key] = true
			}
		}
		return "", names, nil
	default:
		return "", nil, fmt.Errorf("不支持的 BetterGI 任务类型 %q", kind)
	}
}

// Arguments returns individual argv elements; it never builds a shell command.
func Arguments(kind, installDir, name string, groups []string, pending PendingGroups) ([]string, error) {
	name, groups, err := NormalizeTargets(kind, name, groups)
	if err != nil {
		return nil, err
	}
	if kind == OneDragon {
		return []string{"--startOneDragon", name}, nil
	}
	if kind == ContinueOneDragon {
		if pending == nil {
			return nil, errors.New("一条龙进度服务未就绪")
		}
		groups, err = pending(installDir, name)
		if err != nil {
			return nil, err
		}
		_, groups, err = NormalizeTargets(Groups, "", groups)
		if err != nil {
			return nil, err
		}
	}
	return append([]string{"--startGroups"}, groups...), nil
}
