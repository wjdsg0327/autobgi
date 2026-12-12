package SessionActions

import (
	"fmt"
	"net/http"
	"path/filepath"
	"strings"

	"auto-bgi/OneRemote"
	"auto-bgi/models"
	"github.com/gin-gonic/gin"
)

func (s *Service) saveBoundProfile(c *gin.Context) {
	var input OneRemote.ProfileInput
	if err := decodeStrictJSON(c, &input); err != nil { writeHTTPError(c, err); return }
	ids, err := OneRemote.NormalizeSessionActionIDs(input.SessionActionIDs)
	if err != nil { abortError(c, http.StatusBadRequest, "INVALID_REQUEST", err.Error()); return }
	input.SessionActionIDs = ids
	if err := s.Store.validateBindings(ids); err != nil { writeHTTPError(c, err); return }
	OneRemote.WriteRDPProfile(c, c.Param("id"), input)
}

// Check all targets in one snapshot, in the order selected in the profile.
func (s *Store) validateBindings(ids []string) error {
	if len(ids) == 0 { return nil }
	s.mu.Lock()
	defer s.mu.Unlock()
	var templates []models.SessionActionTemplate
	if err := s.db.Select("id", "name", "executable_path").Where("id IN ? AND enabled = ?", ids, true).Find(&templates).Error; err != nil { return err }
	byID := make(map[string]models.SessionActionTemplate, len(templates))
	for _, t := range templates { byID[t.ID] = t }
	paths := make(map[string]string, len(ids))
	for _, id := range ids {
		t, ok := byID[id]; if !ok { return ErrTemplateNotFound }
		path := strings.ToLower(filepath.Clean(strings.TrimSpace(t.ExecutablePath)))
		if previous, ok := paths[path]; ok { return fmt.Errorf("%w: 预定程序「%s」和「%s」会启动同一个程序，请只绑定一个", ErrInvalidTemplate, previous, t.Name) }
		paths[path] = t.Name
	}
	return nil
}
