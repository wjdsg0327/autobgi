package bgiStatus

import (
	"auto-bgi/abgiConstant"
	"auto-bgi/autoLog"
	"errors"
	"net/http"
	"net/url"

	"github.com/gin-gonic/gin"
)

// EatStatisticsAccounts 返回当前脚本中实际存在的账号，默认账号始终排在首位。
func EatStatisticsAccounts(context *gin.Context) {
	directory := abgiConstant.JsPath("营养袋吃药统计", "assets")
	accounts, _, err := listEatStatisticsAccounts(directory)
	if err != nil {
		autoLog.Sugar.Errorf("营养袋吃药统计-读取账号列表失败: %v", err)
		writeEatStatisticsError(context, http.StatusInternalServerError, "读取吃药统计账号失败，请重试")
		return
	}

	// 没有默认账户时使用排序后的首个账号；空目录保持空数组和空默认值。
	defaultAccount := ""
	if len(accounts) > 0 {
		defaultAccount = accounts[0]
	}
	context.JSON(http.StatusOK, gin.H{"accounts": accounts, "default_account": defaultAccount})
}

// EatStatisticsList 按指定账号读取库存快照，未传账号时保持旧接口的默认账户行为。
func EatStatisticsList(context *gin.Context) {
	query, err := url.ParseQuery(context.Request.URL.RawQuery)
	if err != nil {
		writeEatStatisticsError(context, http.StatusBadRequest, "吃药统计账号参数不合法")
		return
	}

	// 空账号和重复账号参数都视为无效请求，避免静默回退到其他用户的数据。
	account := defaultEatStatisticsAccount
	values, explicit := query["account"]
	if explicit {
		if len(values) != 1 || !validEatStatisticsAccount(values[0]) {
			writeEatStatisticsError(context, http.StatusBadRequest, "吃药统计账号参数不合法")
			return
		}
		account = values[0]
	}

	// 逐行记录损坏数据，但文件读取失败时不返回可能不完整的统计结果。
	directory := abgiConstant.JsPath("营养袋吃药统计", "assets")
	data, err := readEatStatisticsAccount(directory, account, explicit, func(line int, parseErr error) {
		autoLog.Sugar.Warnf("营养袋吃药统计-账号[%s]第%d行已跳过: %v", account, line, parseErr)
	})
	if err != nil {
		switch {
		case errors.Is(err, errEatStatisticsInvalidAccount):
			writeEatStatisticsError(context, http.StatusBadRequest, "吃药统计账号参数不合法")
		case errors.Is(err, errEatStatisticsAccountNotFound):
			writeEatStatisticsError(context, http.StatusNotFound, "吃药统计账号不存在，请刷新账号列表")
		default:
			autoLog.Sugar.Errorf("营养袋吃药统计-读取账号[%s]失败: %v", account, err)
			writeEatStatisticsError(context, http.StatusInternalServerError, "读取吃药统计失败，请重试")
		}
		return
	}
	context.JSON(http.StatusOK, data)
}

// writeEatStatisticsError 同时提供通用错误字段和中文提示，便于页面直接显示。
func writeEatStatisticsError(context *gin.Context, status int, message string) {
	context.JSON(status, gin.H{"error": message, "message": message})
}
