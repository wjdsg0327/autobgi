package ScriptGroup

import (
	"auto-bgi/bgipath"
	"auto-bgi/config"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// GroupSummary 是配置组工作台使用的聚合摘要。
type GroupSummary struct {
	Name                 string     `json:"name"`
	ProjectCount         int        `json:"projectCount"`
	EnabledProjectCount  int        `json:"enabledProjectCount"`
	DisabledProjectCount int        `json:"disabledProjectCount"`
	UpdatedAt            time.Time  `json:"updatedAt"`
	ReadError            string     `json:"readError"`
	Favorite             bool       `json:"favorite"`
	Sort                 int        `json:"sort"`
	CategoryIDs          []uint     `json:"categoryIds"`
	LastStartedAt        *time.Time `json:"lastStartedAt"`
}

type groupSummaryFile struct {
	Projects []struct {
		Status string `json:"status"`
	} `json:"projects"`
}

// ListGroupSummaries 读取全部配置组，并允许单个损坏文件通过 readError 返回。
func ListGroupSummaries() ([]GroupSummary, error) {
	groupDir := filepath.Join(bgipath.UserDirOrDefault(config.Cfg.BetterGIAddress), "ScriptGroup")
	summaries := make([]GroupSummary, 0)

	err := filepath.WalkDir(groupDir, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".json") {
			return nil
		}

		relativePath, err := filepath.Rel(groupDir, path)
		if err != nil {
			return fmt.Errorf("计算配置组相对路径失败: %w", err)
		}

		summary := GroupSummary{
			Name:        strings.TrimSuffix(relativePath, filepath.Ext(relativePath)),
			Sort:        len(summaries),
			CategoryIDs: make([]uint, 0),
		}
		if info, err := entry.Info(); err == nil {
			summary.UpdatedAt = info.ModTime()
		} else {
			summary.ReadError = err.Error()
		}

		data, err := os.ReadFile(path)
		if err != nil {
			summary.ReadError = err.Error()
			summaries = append(summaries, summary)
			return nil
		}

		var group groupSummaryFile
		if err := json.Unmarshal(data, &group); err != nil {
			summary.ReadError = err.Error()
			summaries = append(summaries, summary)
			return nil
		}

		summary.ProjectCount = len(group.Projects)
		for _, project := range group.Projects {
			switch {
			case strings.EqualFold(project.Status, "Enabled"):
				summary.EnabledProjectCount++
			case strings.EqualFold(project.Status, "Disabled"):
				summary.DisabledProjectCount++
			}
		}
		summaries = append(summaries, summary)
		return nil
	})
	if err != nil {
		return nil, err
	}

	sort.SliceStable(summaries, func(i, j int) bool {
		return strings.ToLower(summaries[i].Name) < strings.ToLower(summaries[j].Name)
	})
	for index := range summaries {
		summaries[index].Sort = index
	}
	return summaries, nil
}
