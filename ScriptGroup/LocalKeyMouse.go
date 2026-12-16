package ScriptGroup

import (
	"auto-bgi/bgipath"
	"auto-bgi/config"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/gin-gonic/gin"
)

type LocalKeyMouseScriptInfo struct {
	Name  string `json:"name"`
	Label string `json:"label"`
}

// ListLocalKeyMouseScripts 列出 BetterGI User/KeyMouseScript 目录下的本地键鼠脚本文件。
func (s *ScriptGroupConfig) ListLocalKeyMouseScripts(c *gin.Context) {
	dir := filepath.Join(bgipath.UserDirOrDefault(config.Cfg.BetterGIAddress), "KeyMouseScript")
	entries, err := os.ReadDir(dir)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"status": "success", "data": []LocalKeyMouseScriptInfo{}})
		return
	}

	items := make([]LocalKeyMouseScriptInfo, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.EqualFold(filepath.Ext(name), ".json") {
			continue
		}
		items = append(items, LocalKeyMouseScriptInfo{
			Name:  name,
			Label: strings.TrimSuffix(name, filepath.Ext(name)),
		})
	}

	sort.SliceStable(items, func(i, j int) bool {
		return items[i].Name < items[j].Name
	})

	c.JSON(http.StatusOK, gin.H{"status": "success", "data": items})
}
