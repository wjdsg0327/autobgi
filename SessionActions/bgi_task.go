package SessionActions

import (
	"fmt"

	"auto-bgi/genshin/sessiontask"
)

// A run may override a BetterGI target, never the task type, executable or argv.
// Validate against the saved type before queuing, and only change the run's copy.
func (t *TemplateView) overrideTarget(name *string, groups []string) error {
	if name == nil && groups == nil { return nil }
	switch t.Kind {
	case sessiontask.OneDragon, sessiontask.ContinueOneDragon:
		if name == nil || groups != nil { return fmt.Errorf("%w: 一条龙任务只能更改一条龙名称", ErrInvalidTemplate) }
	case sessiontask.Groups:
		if name != nil || groups == nil { return fmt.Errorf("%w: 配置组任务只能更改配置组列表", ErrInvalidTemplate) }
	default:
		return fmt.Errorf("%w: 自定义程序不支持临时参数", ErrInvalidTemplate)
	}
	if name != nil { t.OneDragonName = *name }
	var err error
	t.OneDragonName, t.GroupNames, err = sessiontask.NormalizeTargets(t.Kind, t.OneDragonName, groups)
	if err != nil { return fmt.Errorf("%w: %v", ErrInvalidTemplate, err) }
	return nil
}
