package SessionActions

import (
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"auto-bgi/auth"
	"github.com/gin-gonic/gin"
)

const claimsContextKey = "sessionActionClaims"

func StrictBearerAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		query, queryErr := url.ParseQuery(c.Request.URL.RawQuery)
		_, hasToken := query["token"]
		_, hasTK := query["tk"]
		authorization := c.Request.Header.Values("Authorization")
		if queryErr != nil || requestHasHeader(c.Request, "apiKey") || hasToken || hasTK || len(authorization) != 1 {
			abortError(c, http.StatusUnauthorized, "BEARER_TOKEN_REQUIRED", "only Authorization: Bearer authentication is accepted")
			return
		}
		header := authorization[0]
		if len(header) < 8 || !strings.EqualFold(header[:7], "Bearer ") || strings.TrimSpace(header[7:]) != header[7:] || strings.ContainsAny(header[7:], " \t\r\n") {
			abortError(c, http.StatusUnauthorized, "BEARER_TOKEN_REQUIRED", "a valid Authorization: Bearer token is required")
			return
		}
		claims, err := auth.ParseToken(header[7:])
		if err != nil {
			abortError(c, http.StatusUnauthorized, "UNAUTHORIZED", "the access token is invalid or expired")
			return
		}
		operator := strings.TrimSpace(claims.Username)
		if operator == "" {
			operator = strings.TrimSpace(claims.Subject)
		}
		if operator == "" {
			abortError(c, http.StatusUnauthorized, "UNAUTHORIZED", "the access token has no authenticated subject")
			return
		}
		c.Set(claimsContextKey, claims)
		c.Set("authUserKey", operator)
		c.Next()
	}
}

func requestHasHeader(request *http.Request, name string) bool {
	if request == nil {
		return false
	}
	for key := range request.Header {
		if strings.EqualFold(key, name) {
			return true
		}
	}
	return false
}

func RequireSameOrigin() gin.HandlerFunc {
	return func(c *gin.Context) {
		origin := strings.TrimSpace(c.GetHeader("Origin"))
		if origin != "" && !sameOriginRequest(origin, c.Request) {
			abortError(c, http.StatusForbidden, "ORIGIN_MISMATCH", "request origin does not match the server")
			return
		}
		c.Next()
	}
}

func sameOriginRequest(origin string, request *http.Request) bool {
	parsed, err := url.Parse(origin)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.User != nil || parsed.Host == "" || parsed.Path != "" || parsed.RawQuery != "" || parsed.Fragment != "" || parsed.Opaque != "" {
		return false
	}
	expectedScheme := "http"
	if request != nil && request.TLS != nil {
		expectedScheme = "https"
	}
	return request != nil && strings.EqualFold(parsed.Scheme, expectedScheme) && strings.EqualFold(parsed.Host, request.Host)
}

func RequireRecentLogin(maxAge time.Duration) gin.HandlerFunc {
	return func(c *gin.Context) {
		value, ok := c.Get(claimsContextKey)
		claims, valid := value.(*auth.MyClaims)
		now := time.Now()
		if !ok || !valid || claims.IssuedAt == nil || claims.IssuedAt.Time.After(now.Add(time.Minute)) || now.Sub(claims.IssuedAt.Time) > maxAge {
			abortError(c, http.StatusForbidden, "RECENT_AUTH_REQUIRED", "sign in again before performing this action")
			return
		}
		c.Next()
	}
}

func RequireStrongCredentials() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !StrongCredentialsConfigured() {
			abortError(c, http.StatusForbidden, "STRONG_CREDENTIALS_REQUIRED", "configure a non-default password of at least 12 characters")
			return
		}
		c.Next()
	}
}

func StrongCredentialsConfigured() bool {
	username := strings.TrimSpace(auth.User.Auth.Username)
	password := auth.User.Auth.Password
	trimmedPassword := strings.TrimSpace(password)
	return utf8.RuneCountInString(trimmedPassword) >= 12 && !strings.EqualFold(trimmedPassword, "abgi") && !strings.EqualFold(trimmedPassword, username)
}

func IsLoopbackRequest(c *gin.Context) bool {
	if c == nil || c.Request == nil {
		return false
	}
	host, _, err := net.SplitHostPort(c.Request.RemoteAddr)
	if err != nil {
		host = c.Request.RemoteAddr
	}
	host = strings.Trim(host, "[]")
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	if strings.Contains(host, ":") {
		return ip.Equal(net.IPv6loopback)
	}
	ipv4 := ip.To4()
	return ipv4 != nil && ipv4[0] == 127
}

func RequireLoopback() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !IsLoopbackRequest(c) {
			abortError(c, http.StatusForbidden, "LOOPBACK_REQUIRED", "template management is available only from this computer")
			return
		}
		c.Next()
	}
}

type rateEntry struct {
	start time.Time
	count int
}
type RateLimiter struct {
	mu      sync.Mutex
	limit   int
	window  time.Duration
	entries map[string]rateEntry
	now     func() time.Time
}

func NewRateLimiter(limit int, window time.Duration) *RateLimiter {
	return &RateLimiter{limit: limit, window: window, entries: make(map[string]rateEntry), now: time.Now}
}

func (r *RateLimiter) Allow(key string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.now()
	entry := r.entries[key]
	if entry.start.IsZero() || now.Sub(entry.start) >= r.window {
		entry = rateEntry{start: now}
	}
	if entry.count >= r.limit {
		r.entries[key] = entry
		return false
	}
	entry.count++
	r.entries[key] = entry
	if len(r.entries) > 1024 {
		for candidate, old := range r.entries {
			if now.Sub(old.start) >= r.window {
				delete(r.entries, candidate)
			}
		}
	}
	return true
}

func abortError(c *gin.Context, status int, code, message string) {
	c.AbortWithStatusJSON(status, gin.H{"code": status, "errorCode": code, "error": message})
}
