# 望月图鉴数据来源

本目录收录望月 v0.6.1 在简体中文界面使用的公开游戏资料，使用该正式版的生成器及固定数据来源重新生成。角色、物品、成就、收集、卡池及养成成本的键名和数据结构均对应此版本，包含千星奇域颂愿物品、摆设价格及合成摩拉成本。带有 `sources` 的数据表保留了上游提交号。

`collection.json` 的 `arcana` 来自本次适配提供的 `arcana.json`，包含 22 张月谕圣牌的编号、简中名称及图标键，对应望月 v0.6.2 之后的界面更新（上游提交 `0796a5d`）。

`collection.json` 的 `quests` 来自[望月 v0.6.6 生成器](https://github.com/Capybara-sea/moongazer/tree/v0.6.6/tools/datagen)输出的 `quests.json`，共 743 项。收集表的其余数据沿用 v0.6.1。

月谕圣牌与武器类型、圣遗物部位图标优先读取望月缓存。缓存缺失时沿用上游的 Snap Hutao 公开图标源。游戏资源的权利归原权利人所有。

Go 模块的 `genshin/moongazer/wish_item_ids.json` 根据望月 v0.5.4 发布包的英文游戏数据和 `item-names.json` 生成，按简体中文、繁体中文、英文、日文和韩文原名查找旧祈愿记录缺少的物品编号。同类重名取最低编号，类型未知时只采用可唯一确定类别的名称。[上游词表生成器](https://github.com/Capybara-sea/moongazer/blob/v0.5.4/tools/datagen/src/captureTables.ts) · [名称匹配规则](https://github.com/Capybara-sea/moongazer/blob/v0.5.4/apps/desktop/src-tauri/src/capture/wishes.rs)

- [Moongazer v0.6.1](https://github.com/Capybara-sea/moongazer/tree/v0.6.1/tools/datagen) 提供数据整理工具，正式版提交为 `8ea15d92b7fe49b1abe905a6779d5cc6329d0c84`。Copyright (c) 2026 Capybara_sea，MIT。
- [DimbreathBot/AnimeGameData](https://github.com/DimbreathBot/AnimeGameData/tree/a311cd77d7dafbd2bedc7d3cac4e986c6125b586) 提供游戏数据与本地化文本。游戏资源的权利归原权利人所有。
- [SnapHutaoRemasteringProject/Snap.Metadata](https://github.com/SnapHutaoRemasteringProject/Snap.Metadata/tree/5acafba64ecff932bd4130bb9d546b9c5f434dac) 提供部分元数据，许可见下文。
- [frzyc/genshin-optimizer](https://github.com/frzyc/genshin-optimizer/tree/f52264cbbf7248ab4e055adc1e96af879ea93036) 为望月生成器提供 GOOD 键名校验参考。

## Snap.Metadata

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
