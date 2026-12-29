package TaskCron

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"

	"auto-bgi/MysSignIn"
	"auto-bgi/ScriptManagement" // 校验脚本队列定时任务使用的持久化配置。
	"auto-bgi/SessionActions"
)

const mysSignInTaskName = "米游社签到"
const sessionActionTaskName = "启动会话程序"

var mysSignInAccountIDPattern = regexp.MustCompile(`^[a-f0-9]{32}$`)

type mysSignInCronData struct {
	AccountIDs []string `json:"accountIds"`
}

type sessionActionCronData struct {
	ProfileID string `json:"profileId"`
	ActionID  string `json:"actionId"`
}

// parseSessionActionCronData validates the stable JSON payload persisted by a
// session-action cron task. Profile and template existence is intentionally
// checked when the task is triggered, so deleting either resource does not
// require rewriting all saved cron entries.
func parseSessionActionCronData(data string) (sessionActionCronData, error) {
	payload, err := SessionActions.ParseTriggerConfig(data)
	if err != nil {
		return sessionActionCronData{}, fmt.Errorf("启动会话程序参数错误: %w", err)
	}
	return sessionActionCronData{ProfileID: payload.ProfileID, ActionID: payload.ActionID}, nil
}

var listMysSignInAccounts = func() ([]MysSignIn.Account, error) {
	manager, err := MysSignIn.DefaultManager()
	if err != nil {
		return nil, err
	}
	return manager.ListAccounts()
}

var startMysSignInAccounts = MysSignIn.StartAccounts

func parseMysSignInCronData(data string) ([]string, error) {
	if strings.TrimSpace(data) == "" {
		return nil, errors.New("米游社签到未指定账号，请编辑定时任务后至少选择一个账号")
	}

	var payload mysSignInCronData
	decoder := json.NewDecoder(bytes.NewBufferString(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&payload); err != nil {
		return nil, fmt.Errorf("米游社签到账号参数必须是合法 JSON: %w", err)
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return nil, errors.New("米游社签到账号参数只能包含一个 JSON 对象")
	}

	seen := make(map[string]bool, len(payload.AccountIDs))
	accountIDs := make([]string, 0, len(payload.AccountIDs))
	for _, rawID := range payload.AccountIDs {
		id := strings.TrimSpace(rawID)
		if !mysSignInAccountIDPattern.MatchString(id) {
			return nil, fmt.Errorf("米游社账号 ID 无效: %q", rawID)
		}
		if !seen[id] {
			seen[id] = true
			accountIDs = append(accountIDs, id)
		}
	}
	if len(accountIDs) == 0 {
		return nil, errors.New("米游社签到至少需要选择一个账号")
	}
	return accountIDs, nil
}

func shortMysSignInAccountID(id string) string {
	if len(id) <= 6 {
		return id
	}
	return id[len(id)-6:]
}

func resolveMysSignInCronAccounts(accountIDs []string, accounts []MysSignIn.Account) ([]string, []string) {
	byID := make(map[string]MysSignIn.Account, len(accounts))
	for _, account := range accounts {
		byID[account.ID] = account
	}

	validIDs := make([]string, 0, len(accountIDs))
	skipped := make([]string, 0)
	for _, id := range accountIDs {
		account, exists := byID[id]
		switch {
		case !exists:
			skipped = append(skipped, fmt.Sprintf("账号 …%s 已删除", shortMysSignInAccountID(id)))
		case !account.Enabled:
			skipped = append(skipped, fmt.Sprintf("账号“%s”已停用", account.Name))
		default:
			validIDs = append(validIDs, id)
		}
	}
	return validIDs, skipped
}

func loadMysSignInCronSelection(data string) ([]string, []string, error) {
	accountIDs, err := parseMysSignInCronData(data)
	if err != nil {
		return nil, nil, err
	}
	accounts, err := listMysSignInAccounts()
	if err != nil {
		return nil, nil, fmt.Errorf("读取米游社签到账号失败: %w", err)
	}
	validIDs, skipped := resolveMysSignInCronAccounts(accountIDs, accounts)
	return validIDs, skipped, nil
}

func validateMysSignInCronDataForSave(data string) error {
	validIDs, skipped, err := loadMysSignInCronSelection(data)
	if err != nil {
		return err
	}
	if len(skipped) > 0 {
		return fmt.Errorf("所选米游社账号不可用: %s", strings.Join(skipped, "；"))
	}
	if len(validIDs) == 0 {
		return errors.New("米游社签到至少需要选择一个已启用账号")
	}
	return nil
}

func validateTaskCronDataForSave(name, data string) error {
	// 更新原神只允许通知和关机两个开关，保存与立即执行使用同一套校验。
	if name == genshinUpdateTaskName || name == genshinPreloadTaskName {
		_, err := parseGenshinUpdateTaskOptions(data)
		return err
	}
	if name == sessionActionTaskName {
		_, err := parseSessionActionCronData(data)
		return err
	}
	// 桌面分身启动允许留空或 JSON 开关对象。
	if name == bgiDesktopAvatarTaskName {
		_, err := parseBgiDesktopAvatarTaskOptions(data)
		return err
	}
	// 分身一条龙兼容旧纯文本名称与 JSON 开关对象，仅允许有效配置名称。
	if name == bgiDesktopAvatarOneDragonTaskName {
		_, err := parseBgiDesktopAvatarOneDragonTaskOptions(data)
		return err
	}
	if name == "启动脚本队列" { // 脚本队列任务必须绑定已经持久化的队列。
		queueName := strings.TrimSpace(data) // 清理定时任务参数中的空白。
		if queueName == "" {                 // 空队列名称无法启动任务。
			return errors.New("工坊队列名称不能为空") // 返回明确的保存错误。
		}
		if _, err := ScriptManagement.GetQueueByName(queueName); err != nil { // 确认队列仍然存在，避免保存失效任务。
			return fmt.Errorf("工坊队列不可用: %w", err) // 保留底层不存在或数据库错误。
		}
		return nil // 队列配置有效。
	}
	if name == bgiLogCleanupTaskName { // 清理 BetterGI 日志任务必须使用正整数保留天数。
		_, err := parseBGILogRetentionDays(data)
		return err
	}
	if name == moongazerTodayArtifactTaskName {
		return validateMoongazerTodayArtifactTaskData(data)
	}
	if name == botCommandTaskName {
		_, err := parseBotCommandCronData(data)
		return err
	}
	if name != mysSignInTaskName {
		return nil
	}
	return validateMysSignInCronDataForSave(data)
}

func runMysSignInCron(data string) (string, []string, error) {
	validIDs, skipped, err := loadMysSignInCronSelection(data)
	if err != nil {
		return "", skipped, err
	}
	if len(validIDs) == 0 {
		return "", skipped, errors.New("已选择的米游社账号均已停用或删除，请编辑定时任务")
	}
	batchID, err := startMysSignInAccounts(validIDs, "cron")
	if err != nil {
		return "", skipped, err
	}
	return batchID, skipped, nil
}
