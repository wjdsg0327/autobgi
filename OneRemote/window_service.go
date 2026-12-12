package OneRemote

import (
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"
)

func (m *SessionManager) joinWindowLocked(current *managedSession, show bool) (*sessionStart, nativeSessionClient, bool, error) {
	if show && current != nil && current.Desired {
		if current.window == nil {
			return nil, nil, true, errWindowMode
		}
		current.window.requestShow()
		viewer, _ := current.client.(nativeSessionClient)
		return current.start, viewer, true, nil
	}
	pending, handled := m.joinActiveStartLocked(current)
	return pending, nil, handled, nil
}

func finishWindowRequest(pending *sessionStart, viewer nativeSessionClient, err error) error {
	if err != nil {
		return err
	}
	if viewer != nil {
		if err := viewer.Show(); err != nil {
			return err
		}
	}
	return pending.result()
}

func (m *SessionManager) setWindowPreference(id, backend string) error {
	if backend != nativeDesktop && backend != webDesktop {
		return errors.New("未知的 RDP 桌面查看方式")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, err := m.store.Get(id); err != nil {
		return err
	}
	if session := m.sessions[id]; session != nil && (session.Desired || session.stopping != nil) {
		return errWindowBusy
	}
	return m.preferences.update(id, backend == nativeDesktop, nil)
}

func localWindowRequest(request *http.Request) bool {
	peer, _, err := net.SplitHostPort(request.RemoteAddr)
	if err != nil {
		return false
	}
	ip := net.ParseIP(peer)
	if ip == nil {
		return false
	}
	if request.Header.Get("Forwarded") != "" || request.Header.Get("X-Forwarded-For") != "" ||
		request.Header.Get("X-Forwarded-Host") != "" || request.Header.Get("X-Real-IP") != "" {
		return false
	}
	server := (&url.URL{Host: request.Host}).Hostname()
	address := net.ParseIP(server)
	local := ip.IsLoopback() && (strings.EqualFold(server, "localhost") || address.IsLoopback())
	if !local {
		endpoint, ok := request.Context().Value(http.LocalAddrContextKey).(*net.TCPAddr)
		if !ok || !endpoint.IP.Equal(ip) || !address.Equal(ip) {
			return false
		}
	}
	if origin := request.Header.Get("Origin"); origin != "" {
		parsed, err := url.Parse(origin)
		scheme := "http"
		if request.TLS != nil {
			scheme = "https"
		}
		return err == nil && parsed.Scheme == scheme && strings.EqualFold(parsed.Host, request.Host)
	}
	return true
}

func RequireLocalWindow(context *gin.Context) {
	if !localWindowRequest(context.Request) {
		context.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "请从运行 ABGI 的电脑打开本机小窗"})
		return
	}
	if err := checkEmbeddedProfileMode(); err != nil {
		context.AbortWithStatusJSON(http.StatusConflict, gin.H{"error": err.Error()})
		return
	}
}

func SetWindowPreference(context *gin.Context) {
	var request struct {
		Backend string `json:"backend" binding:"required,oneof=web native"`
	}
	if err := context.ShouldBindJSON(&request); err != nil {
		context.JSON(http.StatusBadRequest, gin.H{"error": "请选择网页或本机小窗"})
		return
	}
	if err := defaultManager.setWindowPreference(context.Param("id"), request.Backend); err != nil {
		writeProfileError(context, err)
		return
	}
	notifyWindowProfiles()
	context.JSON(http.StatusOK, gin.H{"message": "success"})
}

func OpenProfileWindow(context *gin.Context) {
	if err := openNativeProfile(context.Param("id")); err != nil {
		writeProfileError(context, err)
		return
	}
	context.JSON(http.StatusOK, gin.H{"message": "success"})
}

func OpenNativeWallWindow(context *gin.Context) {
	var request struct {
		ProfileID string `json:"profileId"`
	}
	if context.Request.ContentLength != 0 {
		if err := context.ShouldBindJSON(&request); err != nil {
			context.JSON(http.StatusBadRequest, gin.H{"error": "桌面墙参数格式错误"})
			return
		}
	}
	if err := OpenNativeDesktopWall(strings.TrimSpace(request.ProfileID)); err != nil {
		writeProfileError(context, err)
		return
	}
	context.JSON(http.StatusOK, gin.H{"message": "success"})
}

func openNativeProfile(id string) error {
	if err := checkEmbeddedProfileMode(); err != nil {
		return err
	}
	return defaultManager.requestProfile(id, true)
}
