package auth

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func RDPFeatureMiddleware() gin.HandlerFunc {
	return func(context *gin.Context) {
		if IsRDPEnabled() {
			context.Next()
			return
		}
		context.AbortWithStatusJSON(http.StatusForbidden, gin.H{
			"code":      http.StatusForbidden,
			"errorCode": "RDP_FEATURE_DISABLED",
			"error":     "内置 RDP 功能未启用，请在 abgiUser.yaml 中设置 sys_config.rdp_enabled: true",
		})
	}
}
