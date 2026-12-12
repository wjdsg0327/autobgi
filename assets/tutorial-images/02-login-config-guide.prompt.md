# 登录配置示意图生成记录

- 图片：`02-login-config-guide.png`
- 生成方式：内置 imagegen
- 用途：教程第 3.3 节，解释登录配置文件与网页表单的对应关系。
- 内容依据：`auth/loginMapper.go` 与 `menu/web/src/views/Login.vue`，未使用本机实际凭据。
- 图中内容为示例，不能作为真实界面截图或实际账号信息使用。

## 最终提示词

Use case: infographic-diagram. Asset type: a legible Chinese tutorial configuration image for the ABGI user manual, not a real screenshot. Create a high-resolution landscape educational graphic, approximately 3:2 aspect ratio, with spacious white background, soft pink accents and dark crisp text matching a friendly pink software login UI. Main title exactly: “ABGI 登录：账号和密码在哪里看？” Small subtitle exactly: “配置对应示意图 · 图中账号和密码仅为示例”. Three numbered visual areas, with a clear left-to-right or top-to-bottom reading order. Area 1 title exactly “① 找到配置文件”; display a simple folder path “D:\auto-bgi\” as an example, and two items “auto-bgi.exe” and “abgiUser.yaml”, with abgiUser.yaml highlighted pink. Note below exactly “通常在 ABGI 程序目录；特殊启动方式以工作目录为准”. Area 2 title exactly “② 用记事本打开，找到 auth”; show a clean code card containing these exact four lines, with indentation and ASCII punctuation preserved:

```yaml
# 仅为示例，请使用自己的账号密码
 auth:
   username: "demo_user"
   password: "ExampleOnly_123"
```

Remove the leading one space before auth when drawing; auth is at column zero, username and password are indented two spaces. Highlight username row in blue and password row in pink. Area 3 title exactly “③ 填入网页登录框”; a simplified pink login card titled “ABGI 登录”, with first field label “用户名” and content “demo_user”, second field label “密码” and content “•••••••••••••••”, and a button reading exactly “进入异世界 →”. Draw two clearly separate arrows: username row to 用户名 field, password row to 密码 field. Under the password field add small caption “填入 password 引号内的内容”. Bottom reminder strip exactly: “修改后：保存文件 → 完全退出 ABGI → 重新启动 → 用新账号密码登录”. A small bottom note exactly “首次自动生成的默认账号 / 密码均为 abgi；已修改的以文件实际值为准”. Make all Chinese text readable and correctly spelled; avoid dense tiny captions. Ensure the credential keys are precisely username and password, no substitutions, no fabricated settings buttons, no real account data, no API keys, no group numbers, no watermarks, no unrelated anime characters. This is an explanatory diagram, not a screenshot.
