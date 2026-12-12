package characterDevelopment

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// miaoCharacterDataURL 是 miao-plugin 角色元数据的原始 JSON 地址模板。
const miaoCharacterDataURL = "https://raw.githubusercontent.com/yoimiya-kokomi/miao-plugin/master/resources/meta-gs/character/%s/data.json"

// 在线角色数据查询共享状态集中在这里，方便控制并发和请求超时。
var (
	// characterDataMu 保护 CharacterList 和本地缓存读写，避免并发查询时重复拉取或写坏缓存。
	characterDataMu sync.Mutex
	// miaoHTTPClient 给在线数据请求设置超时，避免角色查询长期阻塞。
	miaoHTTPClient = &http.Client{Timeout: 8 * time.Second}
)

// miaoCharacterData 是从 miao-plugin 读取到的最小角色养成字段集合。
type miaoCharacterData struct {
	Name      string `json:"name"`
	Materials struct {
		Boss   string `json:"boss"`
		Talent string `json:"talent"`
	} `json:"materials"`
}

// FindCharacterData 按“内置数据 -> 本地缓存 -> miao-plugin 在线源”的顺序查找角色养成数据。
func FindCharacterData(name string) (CharacterData, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return CharacterData{}, fmt.Errorf("角色名称不能为空")
	}

	characterDataMu.Lock()
	defer characterDataMu.Unlock()

	// 内置数据最稳定，优先返回；其中已经包含手工维护的 AutoFight。
	if data, ok := CharacterList[name]; ok {
		return data, nil
	}
	// 本地缓存减少网络请求，同时兼容曾经在线查询过的新角色。
	if data, ok := loadCachedCharacterData(name); ok {
		CharacterList[name] = data
		return data, nil
	}

	// 内置和缓存都没有时，最后尝试从 miao-plugin 拉取基础养成材料。
	data, err := fetchMiaoCharacterData(name)
	if err != nil {
		return CharacterData{}, err
	}
	CharacterList[data.Name] = data
	saveCachedCharacterData(data)
	return data, nil
}

// fetchMiaoCharacterData 从 miao-plugin 拉取单个角色的远程元数据。
func fetchMiaoCharacterData(name string) (CharacterData, error) {
	endpoint := fmt.Sprintf(miaoCharacterDataURL, url.PathEscape(name))
	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return CharacterData{}, err
	}
	req.Header.Set("User-Agent", "ABGI character-development-sync")

	// 对不同 HTTP 状态给出更明确的错误，方便用户补数据或排查网络问题。
	resp, err := miaoHTTPClient.Do(req)
	if err != nil {
		return CharacterData{}, fmt.Errorf("在线读取角色养成数据失败：%w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return CharacterData{}, fmt.Errorf("角色缺少养成配置，在线源也未找到：%s", name)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return CharacterData{}, fmt.Errorf("在线读取角色养成数据失败：status=%d", resp.StatusCode)
	}

	// 远程结构只包含材料名，需要再转换成本项目的副本、开放日等字段。
	var remote miaoCharacterData
	if err := json.NewDecoder(resp.Body).Decode(&remote); err != nil {
		return CharacterData{}, fmt.Errorf("解析在线角色养成数据失败：%w", err)
	}
	return convertMiaoCharacterData(name, remote)
}

// convertMiaoCharacterData 将 miao-plugin 材料名转换成本项目使用的 CharacterData。
func convertMiaoCharacterData(requestedName string, remote miaoCharacterData) (CharacterData, error) {
	name := strings.TrimSpace(remote.Name)
	if name == "" {
		// 远程数据缺角色名时使用用户请求名，保证错误和缓存仍可定位。
		name = requestedName
	}

	// miao-plugin 给的是突破材料名，这里映射到 BetterGI 脚本识别的首领名称。
	bossMaterial := strings.TrimSpace(remote.Materials.Boss)
	rankedCopy := "无"
	if bossMaterial != "" {
		var ok bool
		rankedCopy, ok = bossCopyByMiaoMaterial[bossMaterial]
		if !ok {
			return CharacterData{}, fmt.Errorf("角色 %s 的突破材料 %s 缺少 Boss 映射，请补充 bossCopyByMiaoMaterial", name, bossMaterial)
		}
	}

	// 天赋书需要先标准化，再根据副本周期开启表反推出副本和开放日。
	talentBook := normalizeMiaoTalentBook(remote.Materials.Talent)
	talentCopy, talentTime, ok := resolveTalentCopyAndTime(talentBook)
	if talentBook != "" && !ok {
		return CharacterData{}, fmt.Errorf("角色 %s 的天赋书 %s 缺少副本映射", name, talentBook)
	}

	return enrichCharacterData(CharacterData{
		Name:       name,
		RankedCopy: rankedCopy,
		RankedTime: []int{1, 2, 3, 4, 5, 6, 0},
		TalentCopy: talentCopy,
		TalentBook: talentBook,
		TalentTime: talentTime,
	}), nil
}

// normalizeMiaoTalentBook 将“「正义」的哲学”等完整材料名归一为“正义”。
func normalizeMiaoTalentBook(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	// 优先截取书名号中的内容，兼容“教导/指引/哲学”等不同后缀。
	if start := strings.Index(value, "「"); start >= 0 {
		if end := strings.Index(value[start+len("「"):], "」"); end >= 0 {
			return value[start+len("「") : start+len("「")+end]
		}
	}
	value = strings.TrimPrefix(value, "「")
	value = strings.TrimSuffix(value, "」的哲学")
	value = strings.TrimSuffix(value, "」的指引")
	value = strings.TrimSuffix(value, "」的教导")
	return strings.Trim(value, "」")
}

// resolveTalentCopyAndTime 根据天赋书名称查找所属副本和开放日。
func resolveTalentCopyAndTime(talentBook string) (string, []int, bool) {
	talentBook = strings.TrimSpace(talentBook)
	if talentBook == "" {
		return "", nil, false
	}

	for copyName, booksByWeekday := range talentBookByCopyAndWeekday {
		days := make([]int, 0, 3)
		for weekday, book := range booksByWeekday {
			if book == talentBook {
				days = append(days, weekday)
			}
		}
		if len(days) > 0 {
			// 排序后追加周日，保持与内置数据的开放日格式一致。
			sort.Ints(days)
			days = append(days, 0)
			return copyName, days, true
		}
	}
	return "", nil, false
}

// loadCachedCharacterData 从本地缓存读取角色数据，并补齐新版本新增的派生字段。
func loadCachedCharacterData(name string) (CharacterData, bool) {
	cache := readCharacterDataCache()
	data, ok := cache[name]
	if !ok {
		return CharacterData{}, false
	}
	return enrichCharacterData(data), true
}

// saveCachedCharacterData 将在线查询到的角色数据写入项目根目录缓存。
func saveCachedCharacterData(data CharacterData) {
	if strings.TrimSpace(data.Name) == "" {
		return
	}
	cache := readCharacterDataCache()
	cache[data.Name] = data

	// 缓存目录不存在时自动创建；写失败不影响主流程，因此调用方无需感知。
	filename := characterDataCacheFilename()
	if err := os.MkdirAll(filepath.Dir(filename), 0755); err != nil {
		return
	}
	payload, err := json.MarshalIndent(cache, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(filename, payload, 0644)
}

// readCharacterDataCache 读取本地角色缓存，失败时返回空 map 以保持查询流程可继续。
func readCharacterDataCache() map[string]CharacterData {
	filename := characterDataCacheFilename()
	payload, err := os.ReadFile(filename)
	if err != nil {
		return map[string]CharacterData{}
	}

	var cache map[string]CharacterData
	if err := json.Unmarshal(payload, &cache); err != nil {
		return map[string]CharacterData{}
	}
	// 老缓存可能缺 AutoFight 或 TalentBook，读取时统一补齐。
	for name, data := range cache {
		cache[name] = enrichCharacterData(data)
	}
	return cache
}

// characterDataCacheFilename 返回角色在线数据缓存文件路径。
func characterDataCacheFilename() string {
	return filepath.Join(projectRootDir(), "character_development_miao_cache.json")
}

// projectRootDir 从当前目录向上查找 go.mod，用于在开发和运行目录不同的场景定位项目根目录。
func projectRootDir() string {
	dir, err := os.Getwd()
	if err != nil || strings.TrimSpace(dir) == "" {
		if exe, exeErr := os.Executable(); exeErr == nil {
			return filepath.Dir(exe)
		}
		return "."
	}

	for {
		// 找到 go.mod 即认为当前目录是项目根目录。
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return dir
		}
		dir = parent
	}
}

// bossCopyByMiaoMaterial 将 miao-plugin 的突破材料名映射到角色养成脚本使用的首领名称。
var bossCopyByMiaoMaterial = map[string]string{
	"「图比昂装置」":     "实验性场力发生装置",
	"兽境王器":        "黄金王兽",
	"净水之心":        "纯水精灵",
	"凝云鳞甲":        "隐山猊兽",
	"原海麟角":        "千年珍珠骏麟",
	"受祝所缚之印":      "金焰绒翼龙暴君",
	"堕天的落羽":       "守望者·堕天",
	"焰中不灭花枝":      "不灭衍生造物",
	"奇械发条备件·歌裴莉娅": "「冰风组曲」",
	"奇械发条备件·科培琉司": "「冰风组曲」",
	"导光四面体":       "半永恒统辖矩阵",
	"帝皇的决断":       "铁甲熔火帝皇",
	"常暗圆环":        "深罪浸礼者",
	"常燃火种":        "爆炎树",
	"循环式军用月矩核心":   "超重型陆巡舰·机动战垒",
	"恒常机关之心":      "恒常机关阵列",
	"承光的鳞羽":       "蕴光月幻蝶",
	"排异之露":        "无相之水",
	"晶凝之华":        "无相之冰",
	"未熟之玉":        "古岩龙蜥",
	"未能达成超越之水":    "水形幻人",
	"极寒之核":        "急冻树",
	"棱光的断尾":       "蕴光月守宫",
	"永续机芯":        "兆载永劫龙兽",
	"深邃纠缠的凝视":     "深邃摹结株",
	"游空之物的断尾":     "嵌合翼骏狮",
	"漫光的辉角":       "霜夜巡天灵主",
	"灭诤草蔓":        "无相之草",
	"玄岩之塔":        "无相之岩",
	"秘刻金纹的源核":     "秘源机兵·构型械",
	"秘源积气喉":       "秘源机兵·统御械",
	"符纹之齿":        "遗迹巨蛇",
	"精密型月矩力冲鸭模具":  "重拳出击鸭",
	"苍砾蕊羽":        "风蚀沙虫",
	"蕈王钩喙":        "翠翎恐蕈",
	"藏雷野实":        "掣电树",
	"谜土的护符":       "灵觉隐修的迷者",
	"过熟的火榴果":      "贪食匿叶龙山王",
	"金色旋律的断章":     "魔像督军",
	"阴燃之珠":        "无相之火",
	"雷光棱镜":        "无相之雷",
	"雷霆数珠":        "雷音权现",
	"飓风之种":        "无相之风",
	"魇翼枯骸":        "深黯魇语之主",
	"魔偶机心":        "魔偶剑鬼",
	"龙像的无智核":      "熔岩辉龙像",
	"龙嗣伪鳍":        "深海龙蜥之群",
}
