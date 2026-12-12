package bgiStatus

import (
	"auto-bgi/Notice"
	"auto-bgi/ScriptGroup"
	"sync"
	"time"
)

var statusMu sync.RWMutex

// init 将 BGI 日志状态提供给通知模板，避免通知包反向依赖状态包。
func init() {
	Notice.SetNoticeRuntimeStatusProvider(func() Notice.NoticeRuntimeStatus {
		info, runDetail, _ := getStatusSnapshot()
		expectedToEnd := ""
		if !runDetail.ExpectedEndTime.IsZero() {
			expectedToEnd = runDetail.ExpectedEndTime.Format("2006-01-02 15:04:05")
		}
		now := time.Now()
		return Notice.NoticeRuntimeStatus{
			Group:         info.Group,
			Route:         info.MapTrackingLine,
			JSScript:      info.ScriptName,
			JSProgress:    info.JSProgress, // 使用与首页一致的原始脚本进度快照。
			ExpectedToEnd: expectedToEnd,
			Progress:      formatNoticeProgressForStatus(info, runDetail, now),
		}
	})
}

func copyProjects(projects []ScriptGroup.Project) []ScriptGroup.Project {
	if len(projects) == 0 {
		return nil
	}
	copied := make([]ScriptGroup.Project, len(projects))
	copy(copied, projects)
	return copied
}

func updateStatusState(mutator func(info *bgiLogStatus, runDetail *BGIGroupRunDetail, projects *[]ScriptGroup.Project)) {
	statusMu.Lock()
	defer statusMu.Unlock()

	mutator(&BgiLogStatusInfo, &RunDetail, &Projects)
}

func setStatusSnapshot(info bgiLogStatus, runDetail BGIGroupRunDetail, projects []ScriptGroup.Project) {
	statusMu.Lock()
	defer statusMu.Unlock()

	BgiLogStatusInfo = info
	RunDetail = runDetail
	Projects = copyProjects(projects)
}

func getStatusSnapshot() (bgiLogStatus, BGIGroupRunDetail, []ScriptGroup.Project) {
	statusMu.RLock()
	defer statusMu.RUnlock()

	return BgiLogStatusInfo, RunDetail, copyProjects(Projects)
}

func GetStatusInfoSnapshot() bgiLogStatus {
	info, _, _ := getStatusSnapshot()
	return info
}
