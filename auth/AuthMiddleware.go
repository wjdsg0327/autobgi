package auth

import (
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v4"
)

func getUserKeyFromClaims(claims *MyClaims) string {
	if claims == nil {
		return User.Auth.Username
	}
	if claims.Username != "" {
		return claims.Username
	}
	if claims.Subject != "" {
		return claims.Subject
	}
	if claims.Phone == User.Auth.Username+User.Auth.Password {
		return User.Auth.Username
	}
	if claims.Phone != "" {
		return claims.Phone
	}
	return User.Auth.Username
}

func setAuthContext(c *gin.Context, claims *MyClaims) {
	c.Set("authUserKey", getUserKeyFromClaims(claims))
	if claims != nil {
		c.Set("authClaims", claims)
	}
}

func GetAuthUserKey(c *gin.Context) string {
	if c == nil {
		return User.Auth.Username
	}
	if value, ok := c.Get("authUserKey"); ok {
		if userKey, ok := value.(string); ok && userKey != "" {
			return userKey
		}
	}
	return User.Auth.Username
}

func AuthMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		apiKey := c.GetHeader("apiKey")
		if apiKey != "" && apiKey == User.Auth.APIKey {
			setAuthContext(c, &MyClaims{
				Username: User.Auth.Username,
				Phone:    User.Auth.Username,
				RegisteredClaims: jwt.RegisteredClaims{
					Subject: User.Auth.Username,
				},
			})
			c.Next()
			return
		}
		QueryToken := c.Query("token")
		if QueryToken != "" {
			claims, err := ParseToken(QueryToken)
			if err != nil {
				c.JSON(401, gin.H{"code": 401, "errorCode": "UNAUTHORIZED", "error": "未授权"})
				c.Abort()
				return
			}
			setAuthContext(c, claims)
			c.Next()
			return
		}

		tk := c.Query("tk")
		if tk != "" {
			claims, err := ParseToken(tk)
			if err != nil {
				c.JSON(401, gin.H{"code": 401, "errorCode": "UNAUTHORIZED", "error": "未授权"})
				c.Abort()
				return
			}
			setAuthContext(c, claims)
			c.Next()
			return
		}

		token := c.GetHeader("Authorization")
		claims, err := ParseToken(token)
		if err != nil {
			c.JSON(401, gin.H{"code": 401, "errorCode": "UNAUTHORIZED", "error": "未授权"})
			c.Abort()
			return
		}
		setAuthContext(c, claims)
		c.Next()
	}
}
