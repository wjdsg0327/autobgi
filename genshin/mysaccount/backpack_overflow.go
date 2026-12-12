package mysaccount

import (
	"context"
	"errors"
	"sort"
	"strconv"
	"strings"
	"time"
)

// BackpackOverflowThreshold 与页面“大于 8000”一致，边界值本身不属于溢出材料。
const BackpackOverflowThreshold int64 = 8000

// BackpackOverflowSource 由宿主提供全部账户和本地角色，不按签到、摩拉或凭据状态筛选。
type BackpackOverflowSource struct {
	AccountID  string
	Name       string
	Platform   string
	UIDMasked  string
	Roles      []Role
	RolesError string
}

// BackpackOverflowReport 使用独立分组协议，旧版单账户溢出接口不受影响。
type BackpackOverflowReport struct {
	Threshold int64                     `json:"threshold"`
	Accounts  []BackpackOverflowAccount `json:"accounts"`
}

// BackpackOverflowAccount 保留无角色和读取失败账户，避免把局部错误隐藏为检查正常。
type BackpackOverflowAccount struct {
	AccountID string                 `json:"accountId"`
	Name      string                 `json:"name"`
	Platform  string                 `json:"platform"`
	UIDMasked string                 `json:"uidMasked"`
	Status    string                 `json:"status"`
	Message   string                 `json:"message"`
	Roles     []BackpackOverflowRole `json:"roles"`
}

// BackpackOverflowRole 的时间来自历史缓存，状态分别表示完整、过期、不完整、缺失或失败。
type BackpackOverflowRole struct {
	UID        string                 `json:"uid"`
	Region     string                 `json:"region"`
	Nickname   string                 `json:"nickname"`
	RegionName string                 `json:"regionName"`
	CachedAt   *time.Time             `json:"cachedAt"`
	Status     string                 `json:"status"`
	Message    string                 `json:"message"`
	Items      []BackpackOverflowItem `json:"items"`
}

// BackpackOverflowItem 按材料 ID 区分物品，名称单独保留供现有全局拾取黑名单操作使用。
type BackpackOverflowItem struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Category string `json:"category"`
	Number   int64  `json:"number"`
}

// BuildBackpackOverflow 逐角色检查已有缓存，单组异常不终止其他账户，也不复制默认角色库存。
func BuildBackpackOverflow(sources []BackpackOverflowSource, validate func(Selection) error, now time.Time) BackpackOverflowReport {
	result := BackpackOverflowReport{Threshold: BackpackOverflowThreshold, Accounts: make([]BackpackOverflowAccount, 0, len(sources))}
	for _, source := range sources {
		account := BackpackOverflowAccount{
			AccountID: source.AccountID, Name: source.Name, Platform: source.Platform, UIDMasked: source.UIDMasked,
			Status: "ready", Roles: make([]BackpackOverflowRole, 0, len(source.Roles)),
		}
		if source.RolesError != "" {
			account.Status, account.Message = "error", source.RolesError
		} else if len(source.Roles) == 0 {
			account.Status, account.Message = "no_roles", "暂无本地原神角色，请先在米游社账户管理刷新角色"
		} else {
			// 同一角色缓存出现重复引用时只查询一次，账户间的同名或同 UID 仍分别展示。
			seen := make(map[[2]string]bool)
			for _, role := range source.Roles {
				key := [2]string{role.UID, role.Region}
				if seen[key] {
					continue
				}
				seen[key] = true
				account.Roles = append(account.Roles, buildBackpackOverflowRole(source.AccountID, role, validate, now))
			}
		}
		result.Accounts = append(result.Accounts, account)
	}
	return result
}

// buildBackpackOverflowRole 先校验当前账户角色关系，再读取同一身份的缓存；读取历史不要求 CK 有效。
func buildBackpackOverflowRole(accountID string, role Role, validate func(Selection) error, now time.Time) BackpackOverflowRole {
	result := BackpackOverflowRole{
		UID: role.UID, Region: role.Region, Nickname: role.Nickname, RegionName: role.RegionName,
		Status: "error", Items: make([]BackpackOverflowItem, 0),
	}
	selection := Selection{AccountID: accountID, UID: role.UID, Region: role.Region}
	// 汇总必须由宿主注入归属校验，缺少适配器时不能直接使用缓存中的身份声明。
	if validate == nil {
		result.Message = "账户角色校验服务尚未就绪"
		return result
	}
	if err := validate(selection); err != nil {
		result.Message = "账户角色关系校验失败，请在账户管理刷新角色"
		return result
	}
	snapshot, err := ReadBagInfoSnapshot(selection)
	if err != nil {
		result.Message = err.Error()
		if errors.Is(err, ErrBagInfoCacheMissing) {
			result.Status = "missing"
		}
		return result
	}
	result.setSnapshot(snapshot, now)
	return result
}

// setSnapshot 用同一份快照重算时间、状态和超限项，已降到阈值以内的材料及时移除。
func (result *BackpackOverflowRole) setSnapshot(snapshot BagInfoSnapshot, now time.Time) {
	result.CachedAt = nil
	if !snapshot.CachedAt.IsZero() {
		cachedAt := snapshot.CachedAt
		result.CachedAt = &cachedAt
	}
	var conflicts bool
	result.Items, conflicts = backpackOverflowItems(snapshot.BagInfo)
	result.Status = "ready"
	messages := make([]string, 0, 3)
	// 缺少完整分类标记时仍展示已知超限材料，但不能据此断言其他分类没有超限。
	if !snapshot.AllCategories {
		result.Status = "incomplete"
		messages = append(messages, "历史缓存未包含全部材料分类，仅展示已有超限材料")
	}
	if conflicts {
		result.Status = "incomplete"
		messages = append(messages, "同一材料的缓存数量不一致，已保留较大值，请更新背包缓存确认")
	}
	// 旧时间或时钟异常只说明数据可能过时，不触发联网，也不清空仍可查看的历史材料。
	if snapshot.CachedAt.IsZero() || snapshot.CachedAt.After(now) || now.Sub(snapshot.CachedAt) >= bagInfoCacheTTL {
		if result.Status == "ready" {
			result.Status = "stale"
		}
		if snapshot.CachedAt.IsZero() || snapshot.CachedAt.After(now) {
			messages = append(messages, "缓存时间缺失或异常，请按历史记录查看")
		} else {
			messages = append(messages, "缓存已超过 10 分钟，当前结果仅代表上次记录")
		}
	}
	result.Message = strings.Join(messages, "；")
}

// Refresh 同步过期或缺失的角色库存，手动刷新也会同步新鲜库存；单角色失败不影响其他角色。
func (report *BackpackOverflowReport) Refresh(ctx context.Context, force bool, resolve func(Selection) (Identity, error)) error {
	for ai := range report.Accounts {
		account := &report.Accounts[ai]
		for ri := range account.Roles {
			if err := ctx.Err(); err != nil {
				return err
			}
			role := &account.Roles[ri]
			// 国际服没有可用的联网背包服务，始终保留本地角色库存和采集时间。
			if account.Platform == PlatformOS || IsOverseasRegion(role.Region) {
				role.Message = strings.TrimSpace(role.Message + " 国际服仅支持查看本地背包缓存。")
				continue
			}
			if !force && role.Status == "ready" {
				continue
			}
			// 每次只解析当前账户和角色的身份，联网期间由调用方释放账户锁。
			selection := Selection{AccountID: account.AccountID, UID: role.UID, Region: role.Region}
			identity, err := resolve(selection)
			if err != nil {
				role.setRefreshError("角色或登录凭据不可用，请到账户管理检查")
				continue
			}
			// 已发现分类缺项或数量冲突的库存，即使刚刚采集也需重新向上游核对。
			refreshInventory := force || role.Status == "incomplete"
			record, err := getBagInfoWithCache(ctx, identity, func() (map[string][]ChildNode, map[string]int64, error) {
				groups, counts, err := fetchBackpack(ctx, identity, identity.HasMultipleRoles)
				if err != nil {
					return nil, nil, err
				}
				// 联网期间可修改账户，写缓存前确认凭据和角色归属判断仍适用。
				current, err := resolve(selection)
				if err != nil || current.Cookie != identity.Cookie || current.HasMultipleRoles != identity.HasMultipleRoles {
					return nil, nil, errors.New("同步期间账户凭据或角色已变更，请重新刷新")
				}
				return groups, counts, nil
			}, time.Now, false, refreshInventory)
			if cancelErr := ctx.Err(); cancelErr != nil {
				return cancelErr
			}
			// 成功结果和失败回退均带有原始采集时间，缓存缺失时保留起始快照。
			if record.BagInfo != nil {
				role.setSnapshot(record.snapshot(), time.Now())
			}
			if err != nil {
				role.setRefreshError(err.Error())
			}
		}
	}
	return ctx.Err()
}

// setRefreshError 保留上次读到的材料及时间，并提示用户这次同步没有成功。
func (role *BackpackOverflowRole) setRefreshError(reason string) {
	detail := "没有可展示的本地背包缓存"
	switch role.Status {
	case "stale", "incomplete", "ready":
		detail = "显示上次背包缓存"
	}
	role.Status = "refresh_failed"
	role.Message = "同步失败：" + reason + "；" + detail + "。"
}

// backpackOverflowItems 汇总完整分类节点并去重，木材和贵重收集物也参与，角色之间不相加。
func backpackOverflowItems(groups map[string][]ChildNode) ([]BackpackOverflowItem, bool) {
	type material struct {
		item       BackpackOverflowItem
		categories map[string]bool
	}
	materials := make(map[string]*material)
	categories := make([]string, 0, len(groups))
	for category := range groups {
		categories = append(categories, category)
	}
	sort.Strings(categories)
	conflicts := false
	for _, category := range categories {
		for _, node := range groups[category] {
			// 只用去空白后的值判断空名称，展示、去重和黑名单继续使用缓存原名。
			name := node.Name
			if strings.TrimSpace(name) == "" || node.Number < 0 {
				continue
			}
			// 旧缓存缺少有效 ID 时按分类和原名区分，避免不同分类的同名物品被合并。
			key := "id:" + strconv.FormatInt(node.ID, 10)
			if node.ID <= 0 {
				key = "name:" + category + "\x00" + name
			}
			entry := materials[key]
			if entry == nil {
				entry = &material{item: BackpackOverflowItem{ID: node.ID, Name: name, Number: node.Number}, categories: make(map[string]bool)}
				materials[key] = entry
			} else if entry.item.Number != node.Number {
				conflicts = true
				if node.Number > entry.item.Number {
					entry.item.Number = node.Number
				}
			}
			entry.categories[category] = true
		}
	}
	items := make([]BackpackOverflowItem, 0, len(materials))
	for _, entry := range materials {
		if entry.item.Number <= BackpackOverflowThreshold {
			continue
		}
		labels := make([]string, 0, len(entry.categories))
		for category := range entry.categories {
			labels = append(labels, category)
		}
		sort.Strings(labels)
		entry.item.Category = strings.Join(labels, "、")
		items = append(items, entry.item)
	}
	// 数量降序便于先查看最接近上限的材料，平局按原名、ID 和分类保持稳定顺序。
	sort.Slice(items, func(i, j int) bool {
		if items[i].Number != items[j].Number {
			return items[i].Number > items[j].Number
		}
		if items[i].Name != items[j].Name {
			return items[i].Name < items[j].Name
		}
		if items[i].ID != items[j].ID {
			return items[i].ID < items[j].ID
		}
		return items[i].Category < items[j].Category
	})
	return items, conflicts
}
