// Package combatstrategy 提供 TXT 策略编辑、校验和主机连招收藏，不执行游戏操作。
package combatstrategy

import (
	"fmt"
	"strings"
)

// MaxBytes 限制单份策略及连招正文，避免编辑器加载异常大文件。
const MaxBytes = 128 * 1024
const DocURL = "https://www.bettergi.com/feats/task/domain.html"

// Action 同时驱动中文表单、补全和前后端参数校验。
type Action struct {
	Method      string   `json:"method"`
	Label       string   `json:"label"`
	Aliases     []string `json:"aliases"`
	Kind        string   `json:"kind"`
	Min         int      `json:"min"`
	Max         int      `json:"max"`
	Example     string   `json:"example"`
	Description string   `json:"description"`
}

// Character 保存标准角色名和 BetterGI 可识别的别名。
type Character struct {
	Name           string   `json:"name"`                     // 保存 BetterGI 使用的官方角色名。
	Aliases        []string `json:"aliases"`                  // 保存 BetterGI 可识别的角色别名。
	ID             string   `json:"id,omitempty"`             // 保存战斗资产中的角色编号。
	NameEn         string   `json:"nameEn,omitempty"`         // 保存战斗资产中的英文名称。
	ElementalType  string   `json:"elementalType,omitempty"`  // 保存战斗资产中的元素类型。
	Weapon         string   `json:"weapon,omitempty"`         // 保存战斗资产中的武器类型编号。
	SkillCD        float64  `json:"skillCD,omitempty"`        // 保存 BetterGI 资产提供的点按战技冷却。
	SkillHoldCD    float64  `json:"skillHoldCD,omitempty"`    // 保存 BetterGI 资产提供的长按战技冷却。
	BurstCD        float64  `json:"burstCD,omitempty"`        // 保存 BetterGI 资产提供的元素爆发冷却。
	NormalAttack   *bool    `json:"normalAttack,omitempty"`   // 保存资产是否标记普通攻击能力。
	ElementalSkill *bool    `json:"elementalSkill,omitempty"` // 保存资产是否标记元素战技能力。
	StrategyCount  int      `json:"strategyCount"`            // 合并项目已有的内置策略数量。
}

// Snippet 既表示只读内置连招，也表示可版本检查的主机收藏。
type Snippet struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Character   string `json:"character"`
	Description string `json:"description"`
	Content     string `json:"content"`
	Source      string `json:"source"`
	Category    string `json:"category"`
	Version     string `json:"version"`
}

// Catalog 统一下发语法资料，避免界面动作库与保存校验各自演进。
type Catalog struct {
	Actions    []Action    `json:"actions"`
	Characters []Character `json:"characters"`
	Snippets   []Snippet   `json:"snippets"`
	DocURL     string      `json:"docUrl"`
	MaxBytes   int         `json:"maxBytes"`
	Keys       []string    `json:"keys"`
}

// KeyNames 对齐 Windows 虚拟键名称，不接受仅长得像按键的任意字符串。
func KeyNames() []string {
	result := strings.Fields("LBUTTON RBUTTON CANCEL MBUTTON XBUTTON1 XBUTTON2 BACK TAB CLEAR RETURN SHIFT CONTROL MENU PAUSE CAPITAL KANA HANGUL IME_ON JUNJA FINAL HANJA KANJI IME_OFF ESCAPE CONVERT NONCONVERT ACCEPT MODECHANGE SPACE PRIOR NEXT END HOME LEFT UP RIGHT DOWN SELECT PRINT EXECUTE SNAPSHOT INSERT DELETE HELP LWIN RWIN APPS SLEEP MULTIPLY ADD SEPARATOR SUBTRACT DECIMAL DIVIDE NUMLOCK SCROLL LSHIFT RSHIFT LCONTROL RCONTROL LMENU RMENU BROWSER_BACK BROWSER_FORWARD BROWSER_REFRESH BROWSER_STOP BROWSER_SEARCH BROWSER_FAVORITES BROWSER_HOME VOLUME_MUTE VOLUME_DOWN VOLUME_UP MEDIA_NEXT_TRACK MEDIA_PREV_TRACK MEDIA_STOP MEDIA_PLAY_PAUSE LAUNCH_MAIL LAUNCH_MEDIA_SELECT LAUNCH_APP1 LAUNCH_APP2 OEM_1 OEM_PLUS OEM_COMMA OEM_MINUS OEM_PERIOD OEM_2 OEM_3 OEM_4 OEM_5 OEM_6 OEM_7 OEM_8 OEM_102 PROCESSKEY PACKET ATTN CRSEL EXSEL EREOF PLAY ZOOM NONAME PA1 OEM_CLEAR")
	for char := 'A'; char <= 'Z'; char++ {
		result = append(result, string(char))
	}
	for index := 0; index < 10; index++ {
		result = append(result, fmt.Sprint(index), fmt.Sprintf("NUMPAD%d", index))
	}
	for index := 1; index <= 24; index++ {
		result = append(result, fmt.Sprintf("F%d", index))
	}
	return result
}

// Actions 以 BetterGI Method 和 CombatCommand 的真实可执行指令为依据；不提供尚未实现的 aim。
func Actions() []Action {
	return []Action{
		{"skill", "元素战技 E", []string{"e"}, "skill", 0, 3, "e", "hold 长按；wait 等待冷却；fast 冷却未好时跳过，fast 与 wait 不同时选择。"},
		{"burst", "元素爆发 Q", []string{"q"}, "none", 0, 0, "q", "释放元素爆发，宿主会等待施法；实际表现受能量和游戏状态影响。"},
		{"attack", "普通攻击", []string{"普攻", "普通攻击"}, "seconds", 0, 1, "attack(0.5)", "可选持续时间，单位秒；按时间点击，不代表精确攻击段数。"},
		{"charge", "重击", []string{"重击"}, "seconds", 0, 1, "charge(0.3)", "可选长按时间，单位秒；那维莱特具有宿主特化。"},
		{"wait", "等待", []string{"after", "等待"}, "seconds", 1, 1, "wait(0.3)", "等待指定秒数。"},
		{"ready", "等待动画结束", []string{"完成"}, "none", 0, 0, "ready", "等待大招动画结束；四星角色无效，上限约四秒。"},
		{"dash", "冲刺", []string{"冲刺"}, "seconds", 0, 1, "dash", "可选冲刺时间，单位秒。"},
		{"jump", "跳跃", []string{"j", "跳跃"}, "none", 0, 0, "j", "跳跃一次，可用于取消部分角色的重击后摇。"},
		{"walk", "行走", []string{"行走"}, "walk", 2, 2, "walk(w,0.2)", "方向 w/a/s/d，第二个参数为大于零的秒数。"},
		{"w", "向前", []string{}, "positiveSeconds", 1, 1, "w(0.2)", "向前行走的秒数。"},
		{"a", "向左", []string{}, "positiveSeconds", 1, 1, "a(0.2)", "向左行走的秒数。"},
		{"s", "向后", []string{}, "positiveSeconds", 1, 1, "s(0.2)", "向后行走的秒数。"},
		{"d", "向右", []string{}, "positiveSeconds", 1, 1, "d(0.2)", "向右行走的秒数。"},
		{"check", "检测战斗结束", []string{"检测"}, "none", 0, 0, "check", "依赖 BetterGI 自动战斗设置，不修改该设置。"},
		{"mousedown", "按住鼠标", []string{}, "mouse", 0, 1, "mousedown(left)", "left/right/middle，默认 left；记得使用 mouseup 松开。"},
		{"mouseup", "松开鼠标", []string{}, "mouse", 0, 1, "mouseup(left)", "松开指定鼠标键。"},
		{"click", "单击鼠标", []string{}, "mouse", 0, 1, "click", "left/right/middle，默认 left。"},
		{"moveby", "移动视角", []string{}, "integers", 2, 2, "moveby(100,0)", "鼠标相对移动的 X、Y 整数距离。"},
		{"scroll", "滚动滚轮", []string{"verticalscroll"}, "integers", 1, 1, "scroll(1)", "滚动格数，允许负数。"},
		{"keydown", "按住键盘", []string{}, "key", 1, 1, "keydown(W)", "Windows 虚拟按键，如 W、SPACE、LSHIFT；记得 keyup 松开。"},
		{"keyup", "松开键盘", []string{}, "key", 1, 1, "keyup(W)", "松开对应键盘键。"},
		{"keypress", "点按键盘", []string{}, "key", 1, 1, "keypress(Q)", "点按指定键，不保证技能成功释放。"},
	}
}

// BuiltinSnippets 的角色片段注明来源和前提，不把基础示例标成最优连招。
func BuiltinSnippets() []Snippet {
	rows := []struct{ name, character, content, description string }{
		{"E 接 Q", "", "e,wait(0.3),q", "基础示例，按角色技能调整间隔和出招顺序。"},
		{"Q 接 E", "", "q,wait(0.2),e", "基础示例，需要大招能量充足。"},
		{"长 E", "", "e(hold),wait(0.3)", "适用于需要长按战技的角色。"},
		{"E 后普攻", "", "e,attack(2)", "普攻时长可调，不等于精确攻击次数。"},
		{"重击接冲刺", "", "charge(0.3),wait(0.1),dash,wait(0.1)", "取消后摇示例，受角色和体力限制。"},
		{"重击接跳跃", "", "charge(0.3),wait(0.1),j,wait(0.5)", "取消后摇示例，按游戏帧率调整时间。"},
		{"等待动画", "", "wait(0.1),ready", "ready 对四星角色无效。"},
		{"结束检测", "", "check,wait(0.3)", "检测行为取决于 BetterGI 自动战斗配置。"},
		{"钟离开盾", "钟离", "e(hold),wait(0.3)", "护盾需要长按 E。"},
		{"纳西妲长 E 接 Q", "纳西妲", "e(hold),wait(0.3),q", "长 E 使用宿主转镜头特化。"},
		{"夜兰战技中断", "夜兰", "e,e,wait(0.8)", "第二次 E 用于中断战技；不假设拥有额外战技次数。"},
		{"宵宫 E 后站场", "宵宫", "e,attack(5.5)", "按队伍保护能力调整站场时间。"},
		{"那维莱特重击", "那维莱特", "e,charge(3),q,charge(3),charge(3)", "官方示例节选，需要结合水滴和能量状态调整。"},
		{"万叶下落接 Q", "枫原万叶", "e,attack(0.1),q", "官方示例节选，普攻用于触发下落。"},
		{"胡桃重击取消", "胡桃", "e,wait(0.3),charge(0.3),wait(0.1),dash,wait(0.1)", "官方长连招的起手节选；重复重击时不要重复起手 E，注意体力和命座。"},
		{"可莉走 A", "可莉", "keydown(w),wait(0.08),attack(0.05),keyup(w),wait(0.2)", "官方走 A 示例，按实际帧率调整。"},
	}
	result := make([]Snippet, 0, len(rows))
	for _, row := range rows {
		category := "generic"
		if row.character != "" {
			category = "character"
		}
		result = append(result, Snippet{ID: "builtin-" + row.name, Name: row.name, Character: row.character, Content: row.content, Description: row.description, Source: DocURL, Category: category})
	}
	return result
}
