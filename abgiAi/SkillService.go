package abgiAi

import (
	"auto-bgi/models"
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// --- Skill CRUD handlers ---

func SkillList(c *gin.Context) {
	var skills []models.Skill
	query := models.DB.Order("sort asc, id desc")

	if keyword := strings.TrimSpace(c.Query("keyword")); keyword != "" {
		query = query.Where("name LIKE ? OR description LIKE ?", "%"+keyword+"%", "%"+keyword+"%")
	}
	if skillType := strings.TrimSpace(c.Query("type")); skillType != "" {
		query = query.Where("type = ?", skillType)
	}

	if err := query.Find(&skills).Error; err != nil {
		c.JSON(http.StatusOK, gin.H{"code": 0, "msg": "查询失败", "data": nil})
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": 1, "msg": "ok", "data": skills})
}

func SkillDetail(c *gin.Context) {
	id, err := strconv.ParseUint(c.Query("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"code": 0, "msg": "参数错误"})
		return
	}
	var skill models.Skill
	if err := models.DB.First(&skill, id).Error; err != nil {
		c.JSON(http.StatusOK, gin.H{"code": 0, "msg": "技能不存在"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": 1, "msg": "ok", "data": skill})
}

func SkillCreate(c *gin.Context) {
	var skill models.Skill
	if err := c.ShouldBindJSON(&skill); err != nil {
		c.JSON(http.StatusOK, gin.H{"code": 0, "msg": "参数错误: " + err.Error()})
		return
	}
	skill.Name = strings.TrimSpace(skill.Name)
	if skill.Name == "" {
		c.JSON(http.StatusOK, gin.H{"code": 0, "msg": "技能名称不能为空"})
		return
	}
	if skill.Type == "" {
		skill.Type = "user"
	}
	if skill.AIMode == "" {
		skill.AIMode = "tool"
	}
	if skill.TriggerType == "" {
		skill.TriggerType = "manual"
	}

	if err := models.DB.Create(&skill).Error; err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			c.JSON(http.StatusOK, gin.H{"code": 0, "msg": "技能名称已存在"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"code": 0, "msg": "创建失败: " + err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": 1, "msg": "创建成功", "data": skill})
}

func SkillUpdate(c *gin.Context) {
	var skill models.Skill
	if err := c.ShouldBindJSON(&skill); err != nil {
		c.JSON(http.StatusOK, gin.H{"code": 0, "msg": "参数错误"})
		return
	}
	if skill.ID == 0 {
		c.JSON(http.StatusOK, gin.H{"code": 0, "msg": "缺少技能ID"})
		return
	}

	updates := map[string]interface{}{
		"name":                 strings.TrimSpace(skill.Name),
		"description":          skill.Description,
		"type":                 skill.Type,
		"trigger_type":         skill.TriggerType,
		"keywords":             skill.Keywords,
		"ai_mode":              skill.AIMode,
		"system_prompt":        skill.SystemPrompt,
		"user_prompt_template": skill.UserPromptTemplate,
		"enabled":              skill.Enabled,
		"sort":                 skill.Sort,
		"icon":                 skill.Icon,
	}

	if err := models.DB.Model(&models.Skill{}).Where("id = ?", skill.ID).Updates(updates).Error; err != nil {
		c.JSON(http.StatusOK, gin.H{"code": 0, "msg": "更新失败: " + err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": 1, "msg": "更新成功"})
}

func SkillDelete(c *gin.Context) {
	id, err := strconv.ParseUint(c.Query("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"code": 0, "msg": "参数错误"})
		return
	}
	if err := models.DB.Where("id = ?", id).Delete(&models.Skill{}).Error; err != nil {
		c.JSON(http.StatusOK, gin.H{"code": 0, "msg": "删除失败"})
		return
	}
	models.DB.Where("skill_id = ?", id).Delete(&models.SkillRunLog{})
	c.JSON(http.StatusOK, gin.H{"code": 1, "msg": "删除成功"})
}

func SkillToggle(c *gin.Context) {
	id, err := strconv.ParseUint(c.Query("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"code": 0, "msg": "参数错误"})
		return
	}
	var skill models.Skill
	if err := models.DB.First(&skill, id).Error; err != nil {
		c.JSON(http.StatusOK, gin.H{"code": 0, "msg": "技能不存在"})
		return
	}
	models.DB.Model(&skill).Update("enabled", !skill.Enabled)
	c.JSON(http.StatusOK, gin.H{"code": 1, "msg": "ok", "data": gin.H{"enabled": !skill.Enabled}})
}

// --- Skill Run ---

type skillRunRequest struct {
	SkillID uint   `json:"skillId"`
	Input   string `json:"input"`
}

func SkillRun(c *gin.Context) {
	var req skillRunRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "参数错误"})
		return
	}

	var skill models.Skill
	if err := models.DB.First(&skill, req.SkillID).Error; err != nil {
		c.JSON(http.StatusOK, gin.H{"code": 0, "msg": "技能不存在"})
		return
	}
	if !skill.Enabled {
		c.JSON(http.StatusOK, gin.H{"code": 0, "msg": "技能已禁用"})
		return
	}

	startTime := time.Now()

	// 构建完整 prompt
	fullPrompt := buildSkillPrompt(skill, req.Input)

	// 调用 AI
	answer, err := AskByMode(c.Request.Context(), skill.AIMode, fullPrompt)

	duration := time.Since(startTime).Milliseconds()

	// 记录运行日志
	log := models.SkillRunLog{
		SkillID:   skill.ID,
		SkillName: skill.Name,
		Input:     req.Input,
		Output:    answer,
		Mode:      skill.AIMode,
		Duration:  duration,
		Success:   err == nil,
	}
	if err != nil {
		log.ErrorMsg = err.Error()
	}
	models.DB.Create(&log)

	if err != nil {
		c.JSON(http.StatusOK, gin.H{"code": 0, "msg": "执行失败: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"code": 1, "msg": "ok", "data": gin.H{
		"output":   answer,
		"duration": duration,
	}})
}

func buildSkillPrompt(skill models.Skill, userInput string) string {
	// 如果有系统提示词，用它来增强行为
	if strings.TrimSpace(skill.SystemPrompt) != "" {
		// 将系统提示词注入到用户提示中
		prompt := skill.UserPromptTemplate
		if prompt == "" {
			prompt = userInput
		} else {
			prompt = strings.ReplaceAll(prompt, "{{input}}", userInput)
		}
		return fmt.Sprintf("[技能指令: %s]\n\n%s\n\n[用户输入]\n%s", skill.SystemPrompt, skill.Description, prompt)
	}

	// 没有系统提示词，直接用模板
	if strings.TrimSpace(skill.UserPromptTemplate) != "" {
		prompt := strings.ReplaceAll(skill.UserPromptTemplate, "{{input}}", userInput)
		return prompt
	}

	// 都没有，直接用用户输入
	return userInput
}

// --- Skill Run streaming ---

func SkillRunStream(c *gin.Context) {
	var req skillRunRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "参数错误"})
		return
	}

	var skill models.Skill
	if err := models.DB.First(&skill, req.SkillID).Error; err != nil {
		c.JSON(http.StatusOK, gin.H{"code": 0, "msg": "技能不存在"})
		return
	}
	if !skill.Enabled {
		c.JSON(http.StatusOK, gin.H{"code": 0, "msg": "技能已禁用"})
		return
	}

	startTime := time.Now()
	fullPrompt := buildSkillPrompt(skill, req.Input)

	answer, err := AskByMode(c.Request.Context(), skill.AIMode, fullPrompt)

	duration := time.Since(startTime).Milliseconds()

	log := models.SkillRunLog{
		SkillID:   skill.ID,
		SkillName: skill.Name,
		Input:     req.Input,
		Output:    answer,
		Mode:      skill.AIMode,
		Duration:  duration,
		Success:   err == nil,
	}
	if err != nil {
		log.ErrorMsg = err.Error()
	}
	models.DB.Create(&log)

	if err != nil {
		c.JSON(http.StatusOK, gin.H{"code": 0, "msg": "执行失败: " + err.Error()})
		return
	}

	c.Header("Content-Type", "text/plain; charset=utf-8")
	c.Header("Cache-Control", "no-cache, no-store, must-revalidate")
	c.Header("Pragma", "no-cache")
	c.Header("X-Accel-Buffering", "no")
	c.Status(http.StatusOK)

	writer := c.Writer
	flusher, ok := writer.(http.Flusher)
	if !ok {
		writer.Write([]byte(answer))
		return
	}

	for _, ch := range answer {
		writer.Write([]byte(string(ch)))
		flusher.Flush()
		time.Sleep(10 * time.Millisecond)
	}
}

// --- Skill Run Logs ---

func SkillRunLogs(c *gin.Context) {
	skillID := c.Query("skillId")
	var logs []models.SkillRunLog
	query := models.DB.Order("id desc").Limit(50)
	if skillID != "" {
		query = query.Where("skill_id = ?", skillID)
	}
	query.Find(&logs)
	c.JSON(http.StatusOK, gin.H{"code": 1, "msg": "ok", "data": logs})
}

func SkillClearLogs(c *gin.Context) {
	skillID := c.Query("skillId")
	if skillID == "" {
		c.JSON(http.StatusOK, gin.H{"code": 0, "msg": "缺少技能ID"})
		return
	}
	models.DB.Where("skill_id = ?", skillID).Delete(&models.SkillRunLog{})
	c.JSON(http.StatusOK, gin.H{"code": 1, "msg": "清空成功"})
}

// --- Skill Import/Export ---

func SkillExport(c *gin.Context) {
	id, err := strconv.ParseUint(c.Query("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"code": 0, "msg": "参数错误"})
		return
	}
	var skill models.Skill
	if err := models.DB.First(&skill, id).Error; err != nil {
		c.JSON(http.StatusOK, gin.H{"code": 0, "msg": "技能不存在"})
		return
	}

	exportData := map[string]interface{}{
		"version":            "1.0",
		"name":               skill.Name,
		"description":        skill.Description,
		"icon":               skill.Icon,
		"triggerType":        skill.TriggerType,
		"keywords":           skill.Keywords,
		"aiMode":             skill.AIMode,
		"systemPrompt":       skill.SystemPrompt,
		"userPromptTemplate": skill.UserPromptTemplate,
	}

	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=skill_%s.json", skill.Name))
	c.JSON(http.StatusOK, exportData)
}

func SkillExportAll(c *gin.Context) {
	var skills []models.Skill
	models.DB.Order("sort asc, id desc").Find(&skills)

	exportList := make([]map[string]interface{}, 0, len(skills))
	for _, s := range skills {
		exportList = append(exportList, map[string]interface{}{
			"name":               s.Name,
			"description":        s.Description,
			"icon":               s.Icon,
			"triggerType":        s.TriggerType,
			"keywords":           s.Keywords,
			"aiMode":             s.AIMode,
			"systemPrompt":       s.SystemPrompt,
			"userPromptTemplate": s.UserPromptTemplate,
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"version": "1.0",
		"skills":  exportList,
	})
}

type importSkillPayload struct {
	Version string            `json:"version"`
	Skills  []importSkillItem `json:"skills"`
}

type importSkillItem struct {
	Name               string `json:"name"`
	Description        string `json:"description"`
	Icon               string `json:"icon"`
	TriggerType        string `json:"triggerType"`
	Keywords           string `json:"keywords"`
	AIMode             string `json:"aiMode"`
	SystemPrompt       string `json:"systemPrompt"`
	UserPromptTemplate string `json:"userPromptTemplate"`
}

func SkillImport(c *gin.Context) {
	var payload importSkillPayload
	if err := c.ShouldBindJSON(&payload); err != nil {
		// 尝试单个技能导入
		var single importSkillItem
		if err2 := c.ShouldBindJSON(&single); err2 != nil {
			c.JSON(http.StatusOK, gin.H{"code": 0, "msg": "JSON 格式错误"})
			return
		}
		payload.Skills = []importSkillItem{single}
	}

	if len(payload.Skills) == 0 {
		c.JSON(http.StatusOK, gin.H{"code": 0, "msg": "没有可导入的技能"})
		return
	}

	imported := 0
	skipped := 0
	for _, item := range payload.Skills {
		name := strings.TrimSpace(item.Name)
		if name == "" {
			continue
		}

		// 检查是否已存在
		var count int64
		models.DB.Model(&models.Skill{}).Where("name = ?", name).Count(&count)
		if count > 0 {
			skipped++
			continue
		}

		skill := models.Skill{
			Name:               name,
			Description:        item.Description,
			Type:               "imported",
			TriggerType:        item.TriggerType,
			Keywords:           item.Keywords,
			AIMode:             item.AIMode,
			SystemPrompt:       item.SystemPrompt,
			UserPromptTemplate: item.UserPromptTemplate,
			Enabled:            true,
			Icon:               item.Icon,
			Source:             "import",
		}
		if skill.AIMode == "" {
			skill.AIMode = "tool"
		}
		if skill.TriggerType == "" {
			skill.TriggerType = "manual"
		}
		models.DB.Create(&skill)
		imported++
	}

	c.JSON(http.StatusOK, gin.H{"code": 1, "msg": fmt.Sprintf("导入完成：%d 个成功，%d 个跳过（已存在）", imported, skipped)})
}

// --- Skill matching for keyword trigger ---

// MatchSkillByKeyword 根据用户输入匹配关键词触发的技能
func MatchSkillByKeyword(input string) *models.Skill {
	input = strings.TrimSpace(input)
	if input == "" {
		return nil
	}

	var skills []models.Skill
	models.DB.Where("enabled = ? AND trigger_type = ? AND keywords != ?", true, "keyword", "").Find(&skills)

	inputLower := strings.ToLower(input)
	for _, skill := range skills {
		keywords := strings.Split(skill.Keywords, ",")
		for _, kw := range keywords {
			kw = strings.TrimSpace(strings.ToLower(kw))
			if kw != "" && strings.Contains(inputLower, kw) {
				return &skill
			}
		}
	}
	return nil
}

// RunMatchedSkill 检查输入是否匹配某个技能，匹配则执行
func RunMatchedSkill(ctx context.Context, input string) (string, bool, error) {
	skill := MatchSkillByKeyword(input)
	if skill == nil {
		return "", false, nil
	}

	fullPrompt := buildSkillPrompt(*skill, input)
	answer, err := AskByMode(ctx, skill.AIMode, fullPrompt)

	// 记录日志
	log := models.SkillRunLog{
		SkillID:   skill.ID,
		SkillName: skill.Name,
		Input:     input,
		Output:    answer,
		Mode:      skill.AIMode,
		Success:   err == nil,
	}
	if err != nil {
		log.ErrorMsg = err.Error()
	}
	models.DB.Create(&log)

	return answer, true, err
}
