# 喵喵圣遗物评分规则

本目录在 ABGI 的 Go 进程中执行 [miao-plugin](https://github.com/yoimiya-kokomi/miao-plugin) 的原生圣遗物评分代码。执行器使用纯 Go 的 goja，不需要用户安装 Node.js，也不需要启动云崽机器人。

`builtin.json.gz` 是随程序内嵌的可用规则快照，包含评分公式、默认权重、圣遗物资料和角色动态规则。内嵌版本为 [`7eb13927ec6cc9b3d55516a61adfcd5de353656f`](https://github.com/yoimiya-kokomi/miao-plugin/commit/7eb13927ec6cc9b3d55516a61adfcd5de353656f)，上游提交时间为 `2026-12-02T11:23:39Z`。快照中的原始文件保留上游路径，每个文件均按 Git blob 格式计算 SHA-1，并与该提交的目录记录核对。

首次查看角色面板时立即使用内置快照或已经校验的本地缓存，同时后台检查官方 `master` 分支。成功检查后间隔 24 小时再次检查；检查失败后，30 分钟后的下一次查看可以重试。缓存默认保存在 `cache/miao-artifact-score.json.gz`。更新会下载同一提交下的全部必要文件，完成内容校验、编译和基础评分验证后再替换快照；网络故障或上游格式不兼容时继续使用已有的可用版本。

同一批角色评分共用同一份快照，后台更新不会让同一页面混用新旧规则。界面返回实际评分使用的规则来源和版本；若当前角色无法执行同步规则，则由调用方使用现有兼容评分并明确标识。

上游代码采用 MIT License，版权归原作者所有。完整原始许可保存在 [LICENSE.miao-plugin](./LICENSE.miao-plugin)，随内嵌快照一同保留。ABGI 的模块适配与受限执行器位于本目录，其余业务层只进行输入和输出字段转换。
