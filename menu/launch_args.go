package menu

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"auto-bgi/tools"
)

// readABGILaunchArgs 在普通启动参数校验通过后，接收上一个实例交接的网页端口。
func readABGILaunchArgs(argv []string) ([]string, int, error) {
	args, port, err := splitABGILaunchArgs(argv)
	if err != nil {
		return nil, 0, err
	}
	port, err = tools.ConfigureRestartWebPort(port)
	return args, port, err
}

// Strip only ABGI's port flag; keep argv[0] and all legacy mode arguments in order.
func splitABGILaunchArgs(argv []string) ([]string, int, error) {
	if len(argv) == 0 {
		return nil, 0, nil
	}
	const flag = "--abgi-web-port"
	filtered := []string{argv[0]}
	port := 0
	for i := 1; i < len(argv); i++ {
		arg := argv[i]
		value, inline := strings.CutPrefix(arg, flag+"=")
		if !inline {
			if arg != flag {
				filtered = append(filtered, arg)
				continue
			}
			i++
			if i >= len(argv) {
				return nil, 0, errors.New("--abgi-web-port 缺少端口值")
			}
			value = argv[i]
		}
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < 1 || parsed > 65535 || port != 0 {
			return nil, 0, fmt.Errorf("--abgi-web-port 必须指定一个 1 到 65535 之间的端口: %q", value)
		}
		port = parsed
	}
	return filtered, port, nil
}
