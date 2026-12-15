package moongazer

import (
	"fmt"
	"strings"
)

// BotBudget 前四项均为可用抽数，结晶额外抽数和常驻缘单独展示。
type BotBudget struct {
	Fates, Primogems, Starglitter, Stardust int64
	Genesis, GenesisExtra, Acquaint         int64
}

// 逐项兼容扩展背包、GOOD 背包和玩家余额，显式零值也有优先级。
func (raw botSnapshot) balance(key, playerKey string) int64 {
	for _, source := range []botObject{raw.GIMaterials, raw.Materials, raw.Player} {
		if n, ok := source.integer(key); ok {
			return max(0, n)
		}
	}
	return max(0, raw.Player.count(playerKey))
}

// 星尘商店只扣本月已购的纠缠之缘，跨月仍沿用已知限额。
func (raw botSnapshot) budget(now int64) *BotBudget {
	shop := raw.Tasks.obj("bargains")
	limit, bought := int64(5), int64(0)
	if at, ok := shop.ms("at"); ok {
		reset, _ := botMonth(now, 1)
		for _, v := range shop.list("fates") {
			fate := botRecord(v)
			if fate.text("item") != "IntertwinedFate" || fate.text("currency") != "MasterlessStardust" {
				continue
			}
			if n, ok := fate.integer("limit"); ok {
				limit = n
			}
			if at >= reset {
				bought = max(0, fate.count("bought"))
			}
			break
		}
	}
	// 创世结晶与剩余原石合并折算，避免分别取整少算一抽。
	gems := raw.balance("Primogem", "primogems")
	crystals := raw.balance("GenesisCrystal", "genesisCrystals")
	return &BotBudget{
		Fates:        raw.balance("IntertwinedFate", "intertwinedFate"),
		Primogems:    gems / 160,
		Starglitter:  raw.balance("MasterlessStarglitter", "starglitter") / 5,
		Stardust:     min(raw.balance("MasterlessStardust", "stardust")/75, max(0, limit-bought)),
		Genesis:      crystals,
		GenesisExtra: (gems%160 + crystals) / 160,
		Acquaint:     raw.balance("AcquaintFate", "acquaintFate"),
	}
}

// 两种消息共用抽数构成和日历顺序，QQ 单独添加标题标记和转义。
func (r BotReport) writeBudgetCalendar(out *strings.Builder, heading string, escape func(string) string) {
	out.WriteString(heading + "当前可用抽数")
	if b := r.Budget; b == nil {
		out.WriteString("\n暂无快照，无法计算可用抽数\n")
	} else {
		fmt.Fprintf(out, "（合计 %d 抽）\n- 纠缠之缘 %d + 原石折算 %d + 星辉 %d + 星尘 %d\n", b.Fates+b.Primogems+b.Starglitter+b.Stardust, b.Fates, b.Primogems, b.Starglitter, b.Stardust)
		if b.Genesis > 0 {
			fmt.Fprintf(out, "- 创世结晶 %d，计入后可多换 %d 抽\n", b.Genesis, b.GenesisExtra)
		}
		if b.Acquaint > 0 {
			fmt.Fprintf(out, "- 相遇之缘 %d（常驻）\n", b.Acquaint)
		}
	}
	// 日历不依赖账号是否有快照。
	out.WriteString(heading + "活动日历\n")
	if len(r.Calendar) == 0 {
		out.WriteString("暂无进行中活动\n")
	}
	for _, line := range r.Calendar {
		fmt.Fprintf(out, "- %s\n", escape(line))
	}
}
