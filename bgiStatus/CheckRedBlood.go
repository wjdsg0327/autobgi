package bgiStatus

import "auto-bgi/redblood"

func init() {
	redblood.SetCurrentRuntimeStatusFunc(func() redblood.RuntimeStatus {
		info := GetStatusInfoSnapshot()
		return redblood.RuntimeStatus{
			Group: info.Group,
			Route: info.MapTrackingLine,
		}
	})
}

// StartRedBloodDetection 开启红血检测。
// 重复调用不会重复启动协程。
func StartRedBloodDetection() {
	redblood.Start()
}

// StopRedBloodDetection 关闭红血检测。
// 关闭后会优雅退出后台检测协程。
func StopRedBloodDetection() {
	redblood.Stop()
}
