package mysaccount

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"
)

// ChildNode 是兼容旧背包页面的分类材料数据。
type ChildNode struct {
	ID         int64
	Name       string
	Icon       string
	ParentID   int64
	ParentName string
	Number     int64
	// QuantityReported 区分接口明确返回的零与仅存在于材料目录的条目。
	QuantityReported bool `json:"quantityReported,omitempty"`
}

// backpackResponse 只接收业务需要的字段；部分米游社背包接口只返回材料数量，不返回角色身份。
type backpackResponse struct {
	Retcode int `json:"retcode"`
	Data    struct {
		UID          string            `json:"game_uid"`
		Region       string            `json:"region"`
		MaterialInfo map[string]*int64 `json:"material_info"`
		Tree         []struct {
			ID       int64  `json:"id"`
			Name     string `json:"name"`
			Children []struct {
				ID   int64  `json:"id"`
				Name string `json:"name"`
				Icon string `json:"icon"`
			} `json:"children"`
		} `json:"tree"`
	} `json:"data"`
}

// fetchBackpackJSON 统一超时和错误处理，错误信息不携带 Cookie 或原始响应。
func fetchBackpackJSON(ctx context.Context, client *http.Client, endpoint, cookie string) (backpackResponse, error) {
	var result backpackResponse
	// 页面取消刷新时，两次上游请求均能随请求上下文及时退出。
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return result, err
	}
	req.Header.Set("Cookie", cookie)
	req.Header.Set("Referer", "https://webstatic.mihoyo.com/")
	req.Header.Set("X-Requested-With", "com.mihoyo.hyperion")
	req.Header.Set("User-Agent", "Mozilla/5.0")
	response, err := client.Do(req)
	if err != nil {
		return result, errors.New("米游社背包请求失败，请稍后重试")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return result, fmt.Errorf("米游社背包接口状态异常: %d", response.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 16<<20)).Decode(&result); err != nil {
		return result, errors.New("米游社背包响应格式异常")
	}
	if result.Retcode != 0 {
		return result, fmt.Errorf("米游社背包接口失败: %d", result.Retcode)
	}
	return result, nil
}

// FetchBackpack 沿用旧接口，但绝不把无法确认归属的材料数量写到默认角色名下。
func FetchBackpack(identity Identity) (map[string][]ChildNode, map[string]int64, error) {
	// 单角色入口沿用账户中心已校验身份的协议，兼容上游省略角色标识。
	return fetchBackpack(context.Background(), identity, false)
}

// fetchBackpack 支持取消以及批量检查所需的严格角色归属校验。
func fetchBackpack(ctx context.Context, identity Identity, requireRoleMatch bool) (map[string][]ChildNode, map[string]int64, error) {
	if err := ValidateSelection(identity.Selection); err != nil {
		return nil, nil, err
	}
	// 当前背包材料来自国服地图服务，国际服角色仅可读取其已有的本地数据。
	if identity.Platform == PlatformOS || IsOverseasRegion(identity.Region) {
		return nil, nil, errors.New("国际服暂不支持联网同步背包材料")
	}
	if identity.Cookie == "" {
		return nil, nil, errors.New("默认账户登录凭据不可用")
	}
	client := &http.Client{Timeout: 30 * time.Second}
	materials, err := fetchBackpackJSON(ctx, client, "https://api-takumi.mihoyo.com/common/map_user/ys_obc/v1/user/sync_game_material_info?map_id=2&app_sn=ys_obc&lang=zh-cn", identity.Cookie)
	if err != nil {
		return nil, nil, err
	}
	// 数量接口只接受 CK，多角色账户必须由上游确认 UID 和区服才能将库存归到一个角色。
	if err := validateBackpackIdentity(identity.Selection, materials, requireRoleMatch); err != nil {
		return nil, nil, err
	}
	tree, err := fetchBackpackJSON(ctx, client, "https://waf-api-takumi.mihoyo.com/common/map_user/ys_obc/v2/map/label/tree?map_id=2&app_sn=ys_obc&lang=zh-cn", identity.Cookie)
	if err != nil {
		return nil, nil, err
	}
	// 完整保留分类和图标，数量来源单独标记，显式返回的 0 也是有效记录。
	groups := make(map[string][]ChildNode)
	for _, group := range tree.Data.Tree {
		for _, item := range group.Children {
			node := ChildNode{ID: item.ID, Name: item.Name, Icon: item.Icon, ParentID: group.ID, ParentName: group.Name}
			if count := materials.Data.MaterialInfo[strconv.FormatInt(item.ID, 10)]; count != nil && *count >= 0 {
				node.Number, node.QuantityReported = *count, true
			}
			groups[group.Name] = append(groups[group.Name], node)
		}
	}
	// 分类目录没有可解析的材料时，保护既有库存并让调用方展示此次同步失败。
	if len(groups) == 0 {
		return nil, nil, errors.New("米游社背包响应缺少材料分类目录")
	}
	return groups, backpackMaterialCounts(groups, false), nil
}

// backpackMaterialCounts 按名称汇总，各分类重复引用的相同材料 ID 只计一次。
func backpackMaterialCounts(groups map[string][]ChildNode, reportedOnly bool) map[string]int64 {
	type materialKey struct {
		name string
		id   int64
	}
	counts := make(map[string]int64)
	seen := make(map[materialKey]bool)
	unknown := make(map[string]bool)
	for _, items := range groups {
		for _, item := range items {
			key := materialKey{item.Name, item.ID}
			if seen[key] {
				continue
			}
			seen[key] = true
			counts[item.Name] += item.Number
			if reportedOnly && !item.QuantityReported {
				unknown[item.Name] = true
			}
		}
	}
	// 同名的不同材料 ID 必须都具备数量才能给自动化返回总数。
	for name := range unknown {
		delete(counts, name)
	}
	return counts
}

// validateBackpackIdentity 按调用场景允许省略角色身份，已返回的身份始终必须匹配。
func validateBackpackIdentity(selection Selection, response backpackResponse, requireRoleMatch bool) error {
	if requireRoleMatch && (response.Data.UID == "" || response.Data.Region == "") {
		return errors.New("账户有多个角色，米游社未返回完整角色身份，无法确认背包归属")
	}
	if response.Data.UID != "" || response.Data.Region != "" {
		if response.Data.UID != selection.UID || response.Data.Region != selection.Region {
			return errors.New("米游社背包返回角色与当前选择不一致，已拒绝写入")
		}
	}
	if response.Data.MaterialInfo == nil {
		return errors.New("米游社背包响应缺少材料数量")
	}
	return nil
}
