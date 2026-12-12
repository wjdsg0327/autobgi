package auth

import "github.com/gin-gonic/gin"

type UserContext struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func LoginService(context *gin.Context) {
	//获取用户提交登录账号和密码
	var user UserContext
	if err := context.ShouldBindJSON(&user); err != nil {
		context.JSON(400, gin.H{ // Use 400 for bad request (malformed JSON)
			"code":      400,
			"errorCode": "INVALID_REQUEST",
			"error":     "无效的请求参数",
		})
		return
	}
	//验证用户名和密码是否正确
	s, err := login(user.Username, user.Password)
	if err != nil {
		if loginErr, ok := err.(*LoginError); ok {
			context.JSON(loginErr.Code, gin.H{
				"code":      loginErr.Code,
				"errorCode": loginErr.ErrorCode,
				"error":     loginErr.Message,
			})
		} else {
			// Handle unexpected errors during login
			context.JSON(500, gin.H{
				"code":      500,
				"errorCode": "INTERNAL_SERVER_ERROR",
				"error":     "服务器内部错误",
			})
		}
		return
	}
	context.JSON(200, gin.H{"code": 200, "aBgiToken": s})
}
