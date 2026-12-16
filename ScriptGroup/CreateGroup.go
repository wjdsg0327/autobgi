package ScriptGroup

import (
	"auto-bgi/autoLog"
	"auto-bgi/bgipath"
	"auto-bgi/config"
	"auto-bgi/genshin/workflow"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"
)

type CreateScriptGroupRequest struct {
	Name string `json:"name"`
}

func (s *ScriptGroupConfig) CreateGroup(c *gin.Context) {
	var req CreateScriptGroupRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "msg": "参数格式错误: " + err.Error()})
		return
	}

	name := strings.TrimSpace(req.Name)
	if err := validateScriptGroupName(name); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "msg": err.Error()})
		return
	}

	// 只在当前有效安装目录下建立配置组，避免误建到 ABGI 自身的目录。
	if info, err := os.Stat(config.Cfg.BetterGIAddress); err != nil || !info.IsDir() {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "msg": "请先在 ABGI 设置中配置有效的 BetterGI 安装目录"})
		return
	}
	groupDir := filepath.Join(bgipath.UserDirOrDefault(config.Cfg.BetterGIAddress), "ScriptGroup")
	// 组名和组序号同时分配，防止多个编排页并发新建造成覆盖。
	workflow.MutationMu.Lock()
	defer workflow.MutationMu.Unlock()
	if err := os.MkdirAll(groupDir, 0755); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "msg": "创建配置组目录失败: " + err.Error()})
		return
	}

	groupFile := filepath.Join(groupDir, name+".json")
	if _, err := os.Stat(groupFile); err == nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "msg": "配置组已存在"})
		return
	} else if !os.IsNotExist(err) {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "msg": "检查配置组失败: " + err.Error()})
		return
	}

	group := ScriptGroupConfig{
		Index: maxScriptGroupIndex(groupDir) + 1,
		Name:  name,
		Config: Config{
			PathingConfig:     defaultPathingConfig(),
			ShellConfig:       ShellConfig{Disable: false, Timeout: 60, NoWindow: true, Output: true},
			EnableShellConfig: false,
		},
		Projects: []Project{},
	}

	data, err := json.MarshalIndent(group, "", "  ")
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "msg": "生成配置组失败: " + err.Error()})
		return
	}

	if err := os.WriteFile(groupFile, data, 0644); err != nil {
		autoLog.Sugar.Errorf("创建配置组文件失败: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "msg": "创建配置组失败: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "success", "msg": "创建成功", "name": name})
}

func validateScriptGroupName(name string) error {
	if name == "" {
		return fmt.Errorf("配置组名称不能为空")
	}
	if strings.Trim(name, ". ") == "" {
		return fmt.Errorf("配置组名称不能只包含点或空格")
	}
	if strings.ContainsAny(name, `\/:*?"<>|`) {
		return fmt.Errorf(`配置组名称不能包含 \ / : * ? " < > |`)
	}
	// 创建与随后打开、删除时使用一致的 Windows 文件名规则。
	if !filepath.IsLocal(name) || strings.HasSuffix(name, ".") || strings.ContainsFunc(name, func(r rune) bool { return r < 32 }) {
		return fmt.Errorf("配置组名称包含无效字符或系统保留名")
	}
	return nil
}

func maxScriptGroupIndex(groupDir string) int {
	entries, err := os.ReadDir(groupDir)
	if err != nil {
		return 0
	}

	maxIndex := 0
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(groupDir, entry.Name()))
		if err != nil {
			continue
		}
		var group ScriptGroupConfig
		if err := json.Unmarshal(data, &group); err != nil {
			continue
		}
		if group.Index > maxIndex {
			maxIndex = group.Index
		}
	}
	return maxIndex
}

func defaultPathingConfig() map[string]interface{} {
	return map[string]interface{}{
		"enabled":                              true,
		"autoPickEnabled":                      true,
		"partyName":                            "",
		"isVisitStatueBeforeSwitchParty":       false,
		"mainAvatarIndex":                      "",
		"guardianAvatarIndex":                  "",
		"guardianElementalSkillSecondInterval": "",
		"guardianElementalSkillLongPress":      false,
		"onlyInTeleportRecover":                false,
		"jsScriptUseEnabled":                   true,
		"soloTaskUseFightEnabled":              true,
		"skipDuring":                           "",
		"useGadgetIntervalMs":                  0,
		"autoSkipEnabled":                      true,
		"autoRunEnabled":                       true,
		"autoEatEnabled":                       false,
		"autoEatConfig": map[string]interface{}{
			"enabled":                    false,
			"showNotification":           true,
			"checkInterval":              150,
			"eatInterval":                1000,
			"testFoodName":               nil,
			"defaultAtkBoostingDishName": "炸萝卜丸子",
			"defaultAdventurersDishName": nil,
			"defaultDefBoostingDishName": nil,
		},
		"hideOnRepeat": false,
		"taskCycleConfig": map[string]interface{}{
			"enable":                          false,
			"boundaryTime":                    0,
			"isBoundaryTimeBasedOnServerTime": false,
			"cycle":                           1,
			"index":                           1,
		},
		"taskCompletionSkipRuleConfig": map[string]interface{}{
			"enable":                          false,
			"skipPolicy":                      "GroupPhysicalPathSkipPolicy",
			"boundaryTime":                    4,
			"isBoundaryTimeBasedOnServerTime": false,
			"lastRunGapSeconds":               -1,
			"referencePoint":                  "EndTime",
		},
		"preExecutionPriorityConfig": map[string]interface{}{
			"enabled":       false,
			"groupNames":    "",
			"maxRetryCount": 1,
		},
		"autoFightEnabled": true,
		"autoFightConfig": map[string]interface{}{
			"strategyName":             "根据队伍自动选择",
			"teamNames":                "",
			"fightFinishDetectEnabled": true,
			"actionSchedulerByCd":      "",
			"onlyPickEliteDropsMode":   "Closed",
			"finishDetectConfig": map[string]interface{}{
				"battleEndProgressBarColor":          "",
				"battleEndProgressBarColorTolerance": "",
				"fastCheckEnabled":                   false,
				"rotateFindEnemyEnabled":             false,
				"fastCheckParams":                    "",
				"checkEndDelay":                      "0.4;钟离,1.4;",
				"beforeDetectDelay":                  "0.4",
				"rotaryFactor":                       12,
				"isFirstCheck":                       false,
				"checkBeforeBurst":                   false,
			},
			"pickDropsAfterFightEnabled": true,
			"pickDropsAfterFightSeconds": 15,
			"battleThresholdForLoot":     nil,
			"kazuhaPickupEnabled":        true,
			"qinDoublePickUp":            false,
			"guardianAvatar":             "",
			"guardianCombatSkip":         false,
			"skipModel":                  false,
			"guardianAvatarHold":         false,
			"burstEnabled":               false,
			"kazuhaPartyName":            "",
			"swimmingEnabled":            true,
			"expBasedPickupEnabled":      false,
			"timeout":                    120,
		},
	}
}
