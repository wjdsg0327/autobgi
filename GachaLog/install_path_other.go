//go:build !windows

package GachaLog

import "errors"

func findRunningGameExecutable() (string, error) {
	return "", errors.New("当前系统不支持从进程读取原神安装路径")
}
