package mysaccount

import (
	"errors"
	"fmt"
	"strings"
	"sync"
)

// ErrDiaryDisabled 表示当前账户主动关闭摩拉更新，批次跳过它并继续其他账户。
var ErrDiaryDisabled = errors.New("该账户已关闭摩拉更新，请到米游社账户管理开启")

// DiaryAccount 只传递定时同步需要的账户索引，凭据由宿主在每个角色开始前读取。
type DiaryAccount struct {
	ID   string
	Name string
}

// DiaryBatchAdapter 由宿主接入账户库、角色刷新、单角色同步和运行日志。
type DiaryBatchAdapter struct {
	Accounts func() ([]DiaryAccount, error)
	Roles    func(string) ([]Role, error)
	Sync     func(string, Role) (status, message string)
	Report   func(DiaryAccount, Role, string, string)
}

// DiaryBatchResult 汇总整轮执行结果，账户加载失败也计入失败项。
type DiaryBatchResult struct {
	Busy      bool
	Accounts  int
	Roles     int
	Succeeded int
	Failed    int
	Limited   int
	Skipped   int
}

// DiaryBatch 防止定时批次重叠，同一轮按账户和角色顺序执行全部操作。
type DiaryBatch struct {
	mu sync.Mutex
}

// Run 每个角色完成后才进入下一个，单项错误和异常不会中断其他角色。
func (batch *DiaryBatch) Run(adapter DiaryBatchAdapter) (DiaryBatchResult, error) {
	if !batch.mu.TryLock() {
		return DiaryBatchResult{Busy: true}, nil
	}
	defer batch.mu.Unlock()

	accounts, err := adapter.Accounts()
	if err != nil {
		return DiaryBatchResult{}, err
	}
	result := DiaryBatchResult{Accounts: len(accounts)}
	seen := make(map[string]bool)
	for _, account := range accounts {
		roles, err := diaryAccountRoles(adapter, account.ID)
		if err != nil {
			// 枚举后被关闭的账户只跳过自身，剩余账户继续按顺序执行。
			if errors.Is(err, ErrDiaryDisabled) {
				result.Skipped++
				adapter.Report(account, Role{}, "disabled", err.Error())
				continue
			}
			result.Failed++
			adapter.Report(account, Role{}, "failed", err.Error())
			continue
		}
		if len(roles) == 0 {
			result.Skipped++
			adapter.Report(account, Role{}, "skipped", "该账户未绑定原神角色")
			continue
		}
		for _, role := range roles {
			// 角色身份按 UID 和区服去重，异常映射不能触发默认账户回退。
			role.UID, role.Region = strings.TrimSpace(role.UID), strings.TrimSpace(role.Region)
			if role.UID == "" || role.Region == "" {
				result.Failed++
				adapter.Report(account, role, "failed", "原神角色缺少 UID 或区服")
				continue
			}
			key := role.UID + "\x00" + role.Region
			if seen[key] {
				result.Skipped++
				adapter.Report(account, role, "skipped", "本轮已处理该原神角色")
				continue
			}
			status, message := syncDiaryRole(adapter, account.ID, role)
			// 该账户在排队或翻页中被关闭时结束其余角色，继续下一个账户。
			if status == "disabled" {
				result.Skipped++
				adapter.Report(account, role, status, message)
				break
			}
			seen[key] = true
			result.Roles++
			switch status {
			case "success":
				result.Succeeded++
			case "limited":
				result.Limited++
			default:
				result.Failed++
			}
			adapter.Report(account, role, status, message)
		}
	}
	return result, nil
}

// diaryAccountRoles 把单账户刷新异常转换为错误，允许继续读取其他账户。
func diaryAccountRoles(adapter DiaryBatchAdapter, id string) (roles []Role, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("刷新账户原神角色异常: %v", recovered)
		}
	}()
	return adapter.Roles(id)
}

// syncDiaryRole 隔离宿主同步异常，失败角色保留自己的水位和重试规则。
func syncDiaryRole(adapter DiaryBatchAdapter, id string, role Role) (status, message string) {
	defer func() {
		if recovered := recover(); recovered != nil {
			status, message = "failed", fmt.Sprintf("角色摩拉同步异常: %v", recovered)
		}
	}()
	return adapter.Sync(id, role)
}
