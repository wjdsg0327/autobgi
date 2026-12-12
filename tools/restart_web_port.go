package tools

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
)

// 重启助手会继承并传递此变量，新实例读取后立即清除，避免影响之后启动的其他程序。
const restartWebPortEnv = "AUTOBGI_RESTART_WEB_PORT"

// restartWebPort 仅在当前 ABGI 实例初始化时赋值，之后供各重启入口只读。
var restartWebPort int

// ConfigureRestartWebPort 优先保留调用方明确指定的端口，同时消费助手传来的端口。
func ConfigureRestartWebPort(explicitPort int) (int, error) {
	inherited, exists := os.LookupEnv(restartWebPortEnv)
	if exists {
		// 即使显式参数已覆盖继承值，也要清除旧值，避免传给普通子进程。
		if err := os.Unsetenv(restartWebPortEnv); err != nil {
			return 0, fmt.Errorf("清除重启助手的网页端口失败: %w", err)
		}
		if explicitPort == 0 {
			port, err := strconv.Atoi(inherited)
			if err != nil || port < 1 || port > 65535 {
				return 0, fmt.Errorf("重启助手传入的网页端口无效: %q", inherited)
			}
			explicitPort = port
		}
	}
	// 连续重启时，新实例继续传递它刚采用的端口。
	restartWebPort = explicitPort
	return explicitPort, nil
}

// setRestartWebPortEnv 只调整本次助手的子进程环境，保留默认实例的选端口规则。
func setRestartWebPortEnv(cmd *exec.Cmd) {
	if restartWebPort > 0 {
		cmd.Env = append(cmd.Environ(), restartWebPortEnv+"="+strconv.Itoa(restartWebPort))
	}
}
