package monitor

// Outcome 是日志编排用来判断是否可以执行下一个行为的巡检结果。
type Outcome string

const (
	// OutcomeNormal 表示初次检查已确认正常游戏画面。
	OutcomeNormal Outcome = "normal"
	// OutcomeRecovered 表示采取补救后，重新截图确认游戏恢复正常。
	OutcomeRecovered Outcome = "recovered"
	// OutcomeSkipped 表示本轮没有可检查的游戏窗口，或桌面正被其他巡检占用。
	OutcomeSkipped Outcome = "skipped"
	// OutcomeUnconfirmed 表示加载中、无法确认画面或补救失败。
	OutcomeUnconfirmed Outcome = "unconfirmed"
)
