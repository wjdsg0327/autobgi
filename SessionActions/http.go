package SessionActions

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// RegisterRoutes registers an independent strict-auth route tree. Do not place
// it below auth.AuthMiddleware: the legacy middleware does not accept Bearer syntax.
func RegisterRoutes(router gin.IRouter, service *Service) {
	group := router.Group("/api/session-actions", RequireSameOrigin(), StrictBearerAuth())
	group.GET("/status", service.status)
	group.GET("/catalog", service.requireEnabled(), service.catalog)
	group.GET("/runs", service.requireEnabled(), service.listRuns)
	group.GET("/runs/:id", service.requireEnabled(), service.getRun)
	group.POST("/runs", service.requireEnabled(), RequireStrongCredentials(), RequireRecentLogin(10*time.Minute), service.startRun)

	profiles := group.Group("/profiles", service.requireEnabled(), RequireRecentLogin(10*time.Minute))
	profiles.POST("", service.saveBoundProfile)
	profiles.PUT("/:id", service.saveBoundProfile)

	templates := group.Group("/templates", service.requireEnabled(), RequireLoopback(), RequireStrongCredentials(), RequireRecentLogin(10*time.Minute))
	templates.GET("", service.listTemplates)
	templates.POST("", service.createTemplate)
	templates.GET("/:id", service.getTemplate)
	templates.PUT("/:id", service.updateTemplate)
	templates.DELETE("/:id", service.deleteTemplate)
}

func (s *Service) requireEnabled() gin.HandlerFunc {
	return func(c *gin.Context) {
		if s == nil || s.Coordinator == nil || !s.Coordinator.Enabled() {
			abortError(c, http.StatusForbidden, "SESSION_ACTIONS_DISABLED", "session actions require session_actions_enabled, RDP, and embedded mode")
			return
		}
		if !StrongCredentialsConfigured() {
			abortError(c, http.StatusForbidden, "STRONG_CREDENTIALS_REQUIRED", "configure a non-default password of at least 12 characters")
			return
		}
		if s.RuntimeError != nil {
			abortError(c, http.StatusServiceUnavailable, "TASK_SCHEDULER_UNAVAILABLE", "Windows Task Scheduler is unavailable")
			return
		}
		c.Next()
	}
}

func (s *Service) status(c *gin.Context) {
	configured := s != nil && s.Coordinator != nil && s.Coordinator.Enabled()
	strongCredentials := StrongCredentialsConfigured()
	enabled := configured && strongCredentials && s.RuntimeError == nil
	reasons := make([]string, 0, 5)
	if s == nil || s.Feature == nil || !s.Feature.SessionActionsEnabled() {
		reasons = append(reasons, "SESSION_ACTIONS_DISABLED")
	}
	if s == nil || s.Feature == nil || !s.Feature.RDPEnabled() {
		reasons = append(reasons, "RDP_FEATURE_DISABLED")
	}
	if s == nil || s.Feature == nil || !s.Feature.EmbeddedMode() {
		reasons = append(reasons, "EMBEDDED_MODE_REQUIRED")
	}
	if !StrongCredentialsConfigured() {
		reasons = append(reasons, "STRONG_CREDENTIALS_REQUIRED")
	}
	if s != nil && s.RuntimeError != nil {
		reasons = append(reasons, "TASK_SCHEDULER_UNAVAILABLE")
	}
	c.JSON(http.StatusOK, gin.H{"status": "success", "data": gin.H{
		"enabled": enabled, "configured": configured, "canManageTemplates": enabled && IsLoopbackRequest(c),
		"strongCredentials": strongCredentials, "reasons": reasons, "reason": strings.Join(reasons, ", "),
	}})
}

func (s *Service) catalog(c *gin.Context) {
	templates, err := s.Store.ListTemplates(true)
	if err != nil {
		writeHTTPError(c, err)
		return
	}
	items := make([]CatalogItem, 0, len(templates))
	for _, template := range templates {
		items = append(items, CatalogItem{ID: template.ID, Name: template.Name, Description: template.Description,
			Kind: template.Kind, OneDragonName: template.OneDragonName, GroupNames: template.GroupNames})
	}
	c.JSON(http.StatusOK, gin.H{"status": "success", "data": items})
}

func (s *Service) listTemplates(c *gin.Context) {
	templates, err := s.Store.ListTemplates(false)
	if err != nil {
		writeHTTPError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success", "data": templates})
}

func (s *Service) getTemplate(c *gin.Context) {
	template, err := s.Store.GetTemplate(strings.TrimSpace(c.Param("id")))
	if err != nil {
		writeHTTPError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success", "data": template})
}

func (s *Service) createTemplate(c *gin.Context) {
	var input TemplateInput
	if err := decodeStrictJSON(c, &input); err != nil {
		writeHTTPError(c, err)
		return
	}
	input, err := ValidateTemplate(input)
	if err != nil {
		writeHTTPError(c, err)
		return
	}
	template, err := s.Store.CreateTemplate(input)
	if err != nil {
		writeHTTPError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"status": "success", "data": template})
}

func (s *Service) updateTemplate(c *gin.Context) {
	var input TemplateInput
	if err := decodeStrictJSON(c, &input); err != nil {
		writeHTTPError(c, err)
		return
	}
	input, err := ValidateTemplate(input)
	if err != nil {
		writeHTTPError(c, err)
		return
	}
	template, err := s.Store.UpdateTemplate(strings.TrimSpace(c.Param("id")), input)
	if err != nil {
		writeHTTPError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success", "data": template})
}

func (s *Service) deleteTemplate(c *gin.Context) {
	if err := s.Store.DeleteTemplate(strings.TrimSpace(c.Param("id"))); err != nil {
		writeHTTPError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (s *Service) startRun(c *gin.Context) {
	var request struct {
		ProfileID string `json:"profileId"`
		ActionID  string `json:"actionId"`
		OverrideTargetName *string `json:"overrideTargetName"`
		OverrideGroupNames []string `json:"overrideGroupNames"`
	}
	if err := decodeStrictJSON(c, &request); err != nil {
		writeHTTPError(c, err)
		return
	}
	operator, _ := c.Get("authUserKey")
	clientIP := directClientIP(c.Request.RemoteAddr)
	if !s.OperatorLimiter.Allow(strings.TrimSpace(toString(operator))) || !s.IPLimiter.Allow(clientIP) {
		abortError(c, http.StatusTooManyRequests, "RATE_LIMITED", "no more than five launches per minute are allowed")
		return
	}
	run, err := s.Coordinator.Enqueue(c.Request.Context(), EnqueueRequest{
		ProfileID: request.ProfileID, ActionID: request.ActionID, Operator: toString(operator), ClientIP: clientIP,
		OverrideTargetName: request.OverrideTargetName, OverrideGroupNames: request.OverrideGroupNames,
	})
	if errors.Is(err, ErrAlreadyRunning) {
		c.JSON(http.StatusConflict, gin.H{"code": http.StatusConflict, "errorCode": "ACTION_ALREADY_RUNNING", "error": err.Error(), "data": run})
		return
	}
	if err != nil {
		writeHTTPError(c, err)
		return
	}
	c.JSON(http.StatusAccepted, gin.H{"status": "accepted", "data": run})
}

func (s *Service) getRun(c *gin.Context) {
	run, err := s.Store.GetRun(strings.TrimSpace(c.Param("id")))
	if err != nil {
		writeHTTPError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success", "data": run})
}

func (s *Service) listRuns(c *gin.Context) {
	page := positiveInt(c.Query("page"), 1)
	pageSize := positiveInt(c.Query("pageSize"), 20)
	if pageSize > 100 {
		pageSize = 100
	}
	runs, total, err := s.Store.ListRuns(pageSize, (page-1)*pageSize)
	if err != nil {
		writeHTTPError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success", "data": gin.H{
		"items": runs, "page": page, "pageSize": pageSize, "total": total,
	}})
}

func decodeStrictJSON(c *gin.Context, target any) error {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 256<<10)
	decoder := json.NewDecoder(c.Request.Body)
	var raw json.RawMessage
	if err := decoder.Decode(&raw); err != nil {
		return errors.New("request body must be valid JSON with only documented fields")
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return errors.New("request body must contain exactly one JSON object")
	}
	allowed, err := documentedJSONFields(target)
	if err != nil || !hasOnlyDocumentedJSONFields(raw, allowed) {
		return errors.New("request body must be a JSON object with only documented, case-sensitive fields")
	}
	strict := json.NewDecoder(bytes.NewReader(raw))
	strict.DisallowUnknownFields()
	if err := strict.Decode(target); err != nil {
		return errors.New("request body must be valid JSON with only documented fields")
	}
	return nil
}

func documentedJSONFields(target any) (map[string]struct{}, error) {
	typeOf := reflect.TypeOf(target)
	if typeOf == nil || typeOf.Kind() != reflect.Pointer || typeOf.Elem().Kind() != reflect.Struct {
		return nil, errors.New("strict JSON target must be a struct pointer")
	}
	fields := make(map[string]struct{}, typeOf.Elem().NumField())
	for index := 0; index < typeOf.Elem().NumField(); index++ {
		field := typeOf.Elem().Field(index)
		name := strings.Split(field.Tag.Get("json"), ",")[0]
		if name == "-" {
			continue
		}
		if name == "" {
			name = field.Name
		}
		fields[name] = struct{}{}
	}
	return fields, nil
}

func hasOnlyDocumentedJSONFields(raw []byte, allowed map[string]struct{}) bool {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	first, err := decoder.Token()
	if err != nil || first != json.Delim('{') {
		return false
	}
	seen := make(map[string]struct{}, len(allowed))
	for decoder.More() {
		token, err := decoder.Token()
		name, ok := token.(string)
		if err != nil || !ok {
			return false
		}
		if _, ok := allowed[name]; !ok {
			return false
		}
		if _, duplicate := seen[name]; duplicate {
			return false
		}
		seen[name] = struct{}{}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return false
		}
	}
	last, err := decoder.Token()
	return err == nil && last == json.Delim('}')
}

func writeHTTPError(c *gin.Context, err error) {
	status, code := http.StatusInternalServerError, "INTERNAL_ERROR"
	switch {
	case errors.Is(err, ErrDisabled):
		status, code = http.StatusForbidden, "SESSION_ACTIONS_DISABLED"
	case errors.Is(err, ErrInvalidTemplate):
		status, code = http.StatusBadRequest, "INVALID_ACTION_TEMPLATE"
	case errors.Is(err, ErrTemplateNotFound):
		status, code = http.StatusNotFound, "ACTION_NOT_FOUND"
	case errors.Is(err, ErrProfileNotFound):
		status, code = http.StatusNotFound, "PROFILE_NOT_FOUND"
	case errors.Is(err, ErrAmbiguousSession):
		status, code = http.StatusConflict, "AMBIGUOUS_RDP_SESSION"
	case errors.Is(err, ErrConsoleSession):
		status, code = http.StatusConflict, "CONSOLE_SESSION_REJECTED"
	case errors.Is(err, ErrNoSession):
		status, code = http.StatusGatewayTimeout, "SESSION_START_TIMEOUT"
	case errors.Is(err, gorm.ErrRecordNotFound):
		status, code = http.StatusNotFound, "RUN_NOT_FOUND"
	case strings.Contains(err.Error(), "required"), strings.Contains(err.Error(), "request body"):
		status, code = http.StatusBadRequest, "INVALID_REQUEST"
	}
	message := safeError(err)
	if code == "INTERNAL_ERROR" {
		message = "the request could not be completed"
	}
	abortError(c, status, code, message)
}

func directClientIP(remoteAddr string) string {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err == nil {
		return host
	}
	return strings.Trim(remoteAddr, "[]")
}
func toString(value any) string {
	if value == nil {
		return ""
	}
	result, _ := value.(string)
	return result
}
func positiveInt(value string, fallback int) int {
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed < 1 {
		return fallback
	}
	return parsed
}
