package auth

import (
	"auto-bgi/autoLog"
	"auto-bgi/config"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"

	"github.com/gin-gonic/gin"
	"github.com/spf13/viper"
)

// LoginError 结构体用于承载登录失败的详细信息
type LoginError struct {
	Code      int    `json:"code"`
	ErrorCode string `json:"errorCode"`
	Message   string `json:"error"`
}

// Error 方法实现 error 接口
func (e *LoginError) Error() string {
	return e.Message
}

type AbgiUser struct {
	Auth struct {
		Username string `mapstructure:"username"`
		Password string `mapstructure:"password"`
		APIKey   string `mapstructure:"api_key"`
	} `mapstructure:"auth"`

	SysConfig struct {
		SystemName            string `mapstructure:"system_name"`
		RDPEnabled            bool   `mapstructure:"rdp_enabled"`
		SessionActionsEnabled bool   `mapstructure:"session_actions_enabled"`
	} `mapstructure:"sys_config"`
}

var User AbgiUser

// 生成安全随机字符串
func generateRandomPassword(length int) (string, error) {
	b := make([]byte, (length+1)/2)

	if _, err := rand.Read(b); err != nil {
		return "", err
	}

	return hex.EncodeToString(b)[:length], nil
}

func InitAuth() {
	configFile := "abgiUser.yaml"

	// 1. 如果文件不存在，自动创建默认配置文件
	if _, err := os.Stat(configFile); os.IsNotExist(err) {
		// 首次运行时生成独立随机凭据，避免格式化模板引用未定义变量。
		password, passwordErr := generateRandomPassword(32)
		if passwordErr != nil {
			panic(passwordErr)
		}
		apiKey, apiKeyErr := generateRandomPassword(48)
		if apiKeyErr != nil {
			panic(apiKeyErr)
		}
		defaultConfig := []byte(fmt.Sprintf(`auth:
  username: "abgi"
  password: "%s"
  api_key: "%s"
sys_config:
  system_name: "abgiUser.yaml查看修改"
  rdp_enabled: false
  session_actions_enabled: false
`, password, apiKey))

		if err := os.WriteFile(configFile, defaultConfig, 0600); err != nil {
			panic(err)
		}

		fmt.Println("已生成默认 abgiUser.yaml")
		//fmt.Println("用户名: abgi")
		//fmt.Println("随机密码:", password)
		//fmt.Println("API Key:", apiKey)
	}

	// 2. 用 viper 加载配置
	viper.SetConfigFile(configFile)
	if err := viper.ReadInConfig(); err != nil {
		panic(err)
	}
	// 3. 定义我们期望的默认值（当配置缺失时使用）
	defaults := map[string]interface{}{
		"auth.username":                      "abgi",
		"auth.password":                      "abgi",
		"auth.api_key":                       "abgi",
		"sys_config.system_name":             "隔壁老王",
		"sys_config.rdp_enabled":             false,
		"sys_config.session_actions_enabled": false,
	}

	// 4. 检查缺失并补上默认值
	changed := false
	for key, def := range defaults {
		if !viper.IsSet(key) {
			viper.Set(key, def)
			changed = true
			autoLog.Sugar.Infof("配置缺失，已设置默认: %s = %v", key, def)
		}
	}

	// 5. 如果有改动，写回配置文件（覆盖原文件）
	if changed {
		if err := viper.WriteConfig(); err != nil {
			// 如果 WriteConfig 失败（比如没有写权限或其他），尝试使用 WriteConfigAs 备选方案
			if err2 := viper.WriteConfigAs(configFile); err2 != nil {
				// 两个都失败则记录并继续（或根据需要 panic）
				fmt.Printf("写回配置失败: %v ; 尝试 WriteConfigAs 也失败: %v\n", err, err2)
			} else {
				fmt.Println("已把补全后的配置写回到文件（WriteConfigAs）")
			}
		} else {
			fmt.Println("已把补全后的配置写回到文件（WriteConfig）")
		}
	}

	// 6. 映射到结构体
	if err := viper.Unmarshal(&User); err != nil {
		panic(err)
	}

	// 注册 jwt
	SetSecret(User.Auth.Password)
}

// 登录获取token
func login(username string, password string) (string, error) {

	// 检查用户名
	if username != viper.GetString("auth.username") {
		return "", &LoginError{Code: 401, ErrorCode: "USER_NOT_FOUND", Message: "账号不存在"}
	}

	// 检查密码
	if password != viper.GetString("auth.password") {
		return "", &LoginError{Code: 401, ErrorCode: "PASSWORD_INCORRECT", Message: "密码错误"}
	}

	// 登录成功
	tokenString, err := MakeToken(viper.GetString("auth.username"))
	if err != nil {
		return "", &LoginError{Code: 401, ErrorCode: "TOKEN_GENERATION_FAILED", Message: "令牌生成失败"}
	}
	return tokenString, nil
}

func GetSystemConfig(context *gin.Context) {

	systemName := viper.GetString("sys_config.system_name")
	context.JSON(200, gin.H{
		"code":                  200,
		"systemName":            systemName + "のABGI",
		"rdpEnabled":            IsRDPEnabled(),
		"sessionActionsEnabled": IsSessionActionsEnabled(),
		"webTheme":              config.NormalizeWebTheme(config.Cfg.WebTheme),
	})

}

func IsRDPEnabled() bool {
	return User.SysConfig.RDPEnabled
}

func IsSessionActionsEnabled() bool {
	return User.SysConfig.SessionActionsEnabled
}
