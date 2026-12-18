# 望月图鉴数据来源

本目录的七个 JSON 文件均使用 [Moongazer v0.7.0](https://github.com/Capybara-sea/moongazer/tree/08a9c135e13e5d0e3bbe453cd2e76de570141e55/tools/datagen) 原始生成器与 `sources.json` 固定来源完整生成，正式版提交为 `08a9c135e13e5d0e3bbe453cd2e76de570141e55`。采用 `apps/desktop/src/generated/` 下的简体中文产物，逐字节保留上游输出结构；不混入旧版本数据。带有 `sources` 的数据表保留了来源提交号。

数据包含 7.3 国服正式版角色、武器与物品，以及上半祈愿「极夜初晓时」「奉星执仪」「神铸赋形」。`overview.json` 的幽境危战 `stygian` 改为按赛季对象映射，包含 `begin`、`end`、`name` 及 `enemies`（名称与图标），并新增 7.3 赛季 `5269014`「霜锋之役」，不再使用 `stygianBegins`；`collection.json` 同步全量摆设、`furnishingTypes`、22 张月谕圣牌、成就版本补全及任务更新，新增 32 项钓鱼兑换商品 `fishingGoods`，任务更新至 724 项并补充 `needs`、`parts`、`achievements`、`missedWith` 关联字段（带 `series` 的任务共 276 项）；`planner.json` 的 `families.weekly` 新增 7.3 周本素材 `EffulgentIllusionsArmor` 与 `EffulgentIllusionsEssence`；`builds.json` 同步 `substatRolls`、`weaponBonuses`、`characterBonuses` 和来自 miao-plugin 的 `markRules`。`activities.json`、`builds.json`、`names.json` 与 `wishes.json` 与上一版保持逐字节一致。

生成方式：在系统临时目录复制 v0.7.0 对应提交的 `tools/datagen` 与缓存，保持固定 `sources.json` 不传 `--update`，执行 `bun tools/datagen/src/main.ts` 生成到临时输出目录后再同步变化的 JSON。`genshin/moongazer/bot_data.json` 依据只读的 `bot_generate.go` 从本目录重新生成；`JsScript/MoongazerDailyPlanner/data/moongazer-data.json` 按原字段投影同步 `planner.json`、材料及角色名称，保留原有 BetterGI 秘境和 Boss 可执行名称映射。

月谕圣牌与武器类型、圣遗物部位图标优先读取望月缓存。缓存缺失时沿用上游的 Snap Hutao 公开图标源。游戏资源的权利归原权利人所有。

Go 模块的 `genshin/moongazer/wish_item_ids.json` 根据同一固定版本 AnimeGameData 的角色、武器表及 EN、CHS、CHT、JP、KR 两组 TextMap 生成，与 v0.7.0 的 [captureTables.ts](https://github.com/Capybara-sea/moongazer/blob/08a9c135e13e5d0e3bbe453cd2e76de570141e55/tools/datagen/src/captureTables.ts) 词表一致。按五种语言原名匹配，同类重名取最低编号，角色仅采用 `10000000 <= id < 11000000`；类型未知时只采用可唯一确定类别的名称，见 [wishes.rs](https://github.com/Capybara-sea/moongazer/blob/08a9c135e13e5d0e3bbe453cd2e76de570141e55/apps/desktop/src-tauri/src/capture/wishes.rs)。

- [Moongazer v0.7.0](https://github.com/Capybara-sea/moongazer/tree/08a9c135e13e5d0e3bbe453cd2e76de570141e55)：`08a9c135e13e5d0e3bbe453cd2e76de570141e55`，数据整理工具，Copyright (c) 2026 Capybara_sea，MIT。
- [DimbreathBot/AnimeGameData 7.3](https://github.com/DimbreathBot/AnimeGameData/tree/663f2f3ea151be236d223b7fc3860df101edfac4)：`663f2f3ea151be236d223b7fc3860df101edfac4`，游戏数据与本地化文本。游戏资源的权利归原权利人所有。
- [SnapHutaoRemasteringProject/Snap.Metadata](https://github.com/SnapHutaoRemasteringProject/Snap.Metadata/tree/71c5591462228cb99c58e33f9134fc7cbc7b6add)：`71c5591462228cb99c58e33f9134fc7cbc7b6add`，部分元数据，MIT 许可见下文。
- [frzyc/genshin-optimizer](https://github.com/frzyc/genshin-optimizer/tree/39eccbe92791c5ca4f43d52dbfc91c93378f6bd0)：`39eccbe92791c5ca4f43d52dbfc91c93378f6bd0`，GOOD 键名校验参考，MIT，Copyright (c) 2020-present, frzyc。
- [yoimiya-kokomi/miao-plugin](https://github.com/yoimiya-kokomi/miao-plugin/tree/af93a8fe6d1aa1c1b74efa7ee94c6832068d8178)：`af93a8fe6d1aa1c1b74efa7ee94c6832068d8178`，圣遗物评分规则，MIT；版权声明与许可全文见下文。

## Snap.Metadata、genshin-optimizer 与 miao-plugin 的 MIT 许可

以下各版权声明对应各自来源，均适用下列 MIT 许可全文：

- Snap.Metadata：Copyright (c) 2022 DGP Studio
- genshin-optimizer：Copyright (c) 2020-present, frzyc
- miao-plugin：Copyright (c) 2023 Yoimiya

MIT License

Copyright (c) 2022 DGP Studio

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
