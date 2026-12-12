package bgiStatus

import (
	"auto-bgi/config"
	"auto-bgi/redblood"
	"strings"
)

var startQFunc = redblood.StartQ
var stopQFunc = redblood.StopQ

// JsLogRestart js日志触发重启
func JsLogRestart(line string) {

	if strings.Contains(line, "执行 \"自动战斗\"") && config.Cfg.Control.IsQScreenshot {
		startQFunc()
	}

	if strings.Contains(line, "识别到战斗结束-s") && config.Cfg.Control.IsQScreenshot {
		stopQFunc()
	}

}
