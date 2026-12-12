package MysSignIn

import (
	"errors"
	"net/http"

	"auto-bgi/Mihoyo"
	"auto-bgi/genshin/mysaccount"
	"github.com/gin-gonic/gin"
)

// accountIdentity 从请求中解析账户中心选择的 UID 和区服，并校验账户角色关系。
func (m *Manager) ResolveAccountIdentity(selection mysaccount.Selection) (string, error) {
	// 所有显式角色操作与默认身份共用平台和归属校验，替换或删除不能拆开快照。
	m.mu.RLock()
	defer m.mu.RUnlock()
	identity, err := m.identityLocked(selection, true)
	return identity.Cookie, err
}

// GetCharacterInfoHandler 历史缓存仅验证账户与角色，不依赖凭据或联网结果。
func GetCharacterInfoHandler(c *gin.Context) {
	manager, ok := managerForRequest(c)
	if !ok {
		return
	}
	identity, err := manager.ResolveRequestIdentity(c.Request.URL.Query(), false)
	if err != nil {
		writeManagerError(c, err, http.StatusBadRequest)
		return
	}
	info, err := Mihoyo.LoadCharacterInfoFromCache(identity.UID, identity.Region)
	if err != nil {
		writeManagerError(c, err, http.StatusBadRequest)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success", "data": info})
}

// RefreshCharacterInfoHandler 所有联网调用均从账户库获取固定身份，禁止接收 URL 凭据。
func RefreshCharacterInfoHandler(c *gin.Context) {
	manager, ok := managerForRequest(c)
	if !ok {
		return
	}
	if _, exists := c.Request.URL.Query()["cookie"]; exists {
		writeManagerError(c, errors.New("请在账户管理保存凭据，接口不接受 Cookie 参数"), http.StatusBadRequest)
		return
	}
	identity, err := manager.ResolveRequestIdentity(c.Request.URL.Query(), true)
	if err != nil {
		writeManagerError(c, err, http.StatusBadRequest)
		return
	}
	info, err := Mihoyo.RefreshCharacterInfoByCookie(identity.Cookie, identity.UID, identity.Region)
	if err != nil {
		writeManagerError(c, err, http.StatusBadRequest)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "success", "message": "更新角色信息成功", "data": info})
}
