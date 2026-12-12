package menu

import (
	"auto-bgi/abgiSSE"
	"auto-bgi/bgiStatus"
	"auto-bgi/config"
	"github.com/gin-gonic/gin"
	"net/http"
	"strings"
)

func GetAppInfo(context *gin.Context) {

	data := make(map[string]any)
	//上线次数
	// 读取联机次数时使用并发安全快照。
	data["上线次数"] = abgiSSE.GetRunCount()
	//查询当前aBgi版本
	//去除空格，\r\n
	Version := strings.TrimSpace(CurrentVersion)
	data["aBgi版本"] = Version
	//最新的aBgi版本
	data["最新aBgi版本"], _ = GetVersion()

	// 应用信息沿用已保存的更新仓库，同时保留历史公版对象、茶包字符串的响应形态。
	data["bgi版本"] = config.BgiCfg.RunForVersion
	versionInfo, _ := bgiStatus.GetBgiUpdateInfo()
	if strings.Contains(strings.ToLower(config.BgiCfg.RunForVersion), "lcb") {
		data["最新bgi版本"] = versionInfo.Version
	} else {
		data["最新bgi版本"] = versionInfo
	}

	context.JSON(http.StatusOK, gin.H{"status": "success", "data": data})

}
