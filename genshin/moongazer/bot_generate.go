//go:build ignore

// 从望月网页端图鉴提取报告使用的数据，更新图鉴后执行 go generate ./moongazer。
package main

import (
	"encoding/json"
	"os"
)

// 生成阶段严格检查源文件，避免打包缺失的图鉴。
func read(name string, dst any) {
	b, err := os.ReadFile("../../menu/web/src/views/moongazer/data/" + name + ".json")
	if err != nil {
		panic(err)
	}
	if err = json.Unmarshal(b, dst); err != nil {
		panic(err)
	}
}

func main() {
	// 赛季、产速和活动均与网页端共用数据源，幽境危战由挑战规则单独处理。
	var data map[string]any
	read("overview", &data)
	out := map[string]any{}
	for _, key := range []string{"realmRates", "theater", "stygian", "stygianBegins"} {
		out[key] = data[key]
	}
	var activities struct {
		Activities map[int]struct{ Name, Type string }
	}
	read("activities", &activities)
	events := map[int]string{}
	for id, a := range activities.Activities {
		if a.Type == "LEY_LINE_CHALLENGE" {
			events[id] = "-"
		} else if a.Name != "" {
			events[id] = a.Name
		}
	}
	out["events"] = events
	b, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		panic(err)
	}
	if err = os.WriteFile("bot_data.json", append(b, '\n'), 0644); err != nil {
		panic(err)
	}
}
