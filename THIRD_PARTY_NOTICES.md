# Third-party notices

## Moongazer

望月模块的七份静态资料及相关派生数据更新至 [Moongazer v0.6.8](https://github.com/Capybara-sea/moongazer/tree/3928cbfdbaae54d00933c291efef00c6fe120cf3)，提交 `3928cbfdbaae54d00933c291efef00c6fe120cf3`；既有界面、快照与统计规则另有基于 v0.4.7 和 v0.5.4 的适配代码。
Copyright (c) 2026 Capybara_sea，按 MIT 许可分发。
许可全文见 `menu/web/src/views/moongazer/upstream/LICENSE`，中文图鉴的数据来源与许可见
`menu/web/src/views/moongazer/data/SOURCES.md`。

v0.6.8 数据生成器固定使用以下来源：

- AnimeGameData 7.3：`663f2f3ea151be236d223b7fc3860df101edfac4`，游戏数据及简体中文等本地化文本，游戏资源权利归原权利人所有。
- Snap.Metadata：`71c5591462228cb99c58e33f9134fc7cbc7b6add`，MIT，Copyright (c) 2022 DGP Studio。
- genshin-optimizer：`39eccbe92791c5ca4f43d52dbfc91c93378f6bd0`，MIT，Copyright (c) 2020-present, frzyc，GOOD 键名校验参考。
- miao-plugin：`af93a8fe6d1aa1c1b74efa7ee94c6832068d8178`，MIT，Copyright (c) 2023 Yoimiya，提供圣遗物评分规则；上述三个 MIT 来源的版权声明与许可全文收录于 `SOURCES.md`。

页面使用望月 0.4.7 随附的更纱黑体 Sarasa UI SC 1.0.43，按界面与图鉴用字生成
Regular 和 SemiBold 两个 WOFF2 子集。SIL Open Font License 1.1 全文位于
`menu/web/src/views/moongazer/fonts/OFL.txt`。导航使用 Lucide 的 Vue 图标，
ISC 与其包含的 Feather 图标 MIT 许可见 `menu/web/src/views/moongazer/upstream/LUCIDE-LICENSE.txt`。

## github.com/nakagami/grdp v0.9.2

- Project: https://github.com/nakagami/grdp
- License: GNU General Public License, version 3
- Copyright: nakagami/grdp contributors, including nakagami, icodeface,
  tomatome, L1ghtman2k, and jonassvatos
- Origin: forked from https://github.com/tomatome/grdp

ABGI includes this library to establish local RDP client connections. The
complete GPLv3 license text distributed by the project is retained at
`third_party/grdp/LICENSE`.

ABGI carries a minimal Go assembler compatibility patch for v0.9.2. The patch
and its upstream issue reference are documented in
`third_party/grdp/ABGI_PATCHES.md`.

ABGI remains licensed under the GNU Affero General Public License, version 3.
