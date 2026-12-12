package tools // 提供在线更新前的内嵌助手准备入口。

import "auto-bgi/updaterpayload" // 使用主程序自带的助手资源。

// PrepareUpdater 在覆盖主程序前验证内嵌助手可以释放，不再下载独立附件。
func PrepareUpdater(executablePath string) error { // 保持现有更新调用兼容。
	_, err := updaterpayload.Ensure(executablePath) // 校验并释放与当前主程序匹配的助手。
	return err                                      // 释放失败时阻止更新替换主程序。
} // 结束更新前准备。
