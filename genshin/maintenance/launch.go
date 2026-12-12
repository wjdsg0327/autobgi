package maintenance

import (
	"path/filepath"
	"strings"
)

// IsLaunchTarget 只识别与原神、BGI 更新冲突的程序，普通程序和 BAT 不受影响。
func IsLaunchTarget(programPath string) bool {
	switch strings.ToLower(filepath.Base(filepath.Clean(programPath))) {
	case "bettergi.exe", "yuanshen.exe", "genshinimpact.exe", "hyp.exe":
		return true
	default:
		return false
	}
}
