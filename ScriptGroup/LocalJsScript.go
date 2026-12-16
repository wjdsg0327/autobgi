package ScriptGroup

import (
	"auto-bgi/bgipath"
	"auto-bgi/config"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"sort"

	"github.com/gin-gonic/gin"
)

type LocalJsScriptInfo struct {
	Name        string `json:"Name"`
	ChineseName string `json:"ChineseName"`
	NowVersion  string `json:"NowVersion"`
}

func (s *ScriptGroupConfig) ListLocalJsScripts(c *gin.Context) {
	scriptDir := filepath.Join(bgipath.UserDirOrDefault(config.Cfg.BetterGIAddress), "JsScript")
	entries, err := os.ReadDir(scriptDir)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"status": "success", "data": []LocalJsScriptInfo{}})
		return
	}

	scripts := make([]LocalJsScriptInfo, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		name := entry.Name()
		chineseName, version := readLocalJsManifest(filepath.Join(scriptDir, name, "manifest.json"))
		if chineseName == "" {
			chineseName = name
		}
		if version == "" {
			version = "未知版本"
		}

		scripts = append(scripts, LocalJsScriptInfo{
			Name:        name,
			ChineseName: chineseName,
			NowVersion:  version,
		})
	}

	sort.SliceStable(scripts, func(i, j int) bool {
		return scripts[i].Name < scripts[j].Name
	})

	c.JSON(http.StatusOK, gin.H{"status": "success", "data": scripts})
}

func readLocalJsManifest(manifestPath string) (string, string) {
	file, err := os.Open(manifestPath)
	if err != nil {
		return "", ""
	}
	defer file.Close()

	var data map[string]interface{}
	if err := json.NewDecoder(file).Decode(&data); err != nil {
		return "", ""
	}

	name, _ := data["name"].(string)
	version, _ := data["version"].(string)
	return name, version
}
