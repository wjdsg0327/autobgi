# ABGI patches for grdp

This directory is an ABGI-maintained fork based on
`github.com/nakagami/grdp` v0.9.12 (commit
`7eab5852fd4155ab8ebddb18f2a25af34c4823f`). The root `go.mod` declares that
version while the local `replace` directive keeps ABGI's customized fork in
use.

The fork retains the upstream package API while adding ABGI-specific RDP
session, graphics, input, reconnect, and automation compatibility changes.
Only compatible fixes from v0.9.12 are imported into the customized fork. The
fork is intentionally not replaced wholesale because ABGI relies on the
behavior listed below.

- `protocol/pdu/ycbcr_amd64.s` and `convert_amd64.s`: replace unsupported
  Intel-style SIMD mnemonics with their Go assembler equivalents
  (`PUNPCKLWL`, `PUNPCKHWL`, `PSRLL`, and `PSLLL`).

Upstream issue: https://github.com/nakagami/grdp/issues/11

- `core/socket.go`: 为 RDP 的 TLS 1.2 连接显式声明现代套件及 RSA/AES
  兼容套件，避免新版 Go 默认移除 RSA 密钥交换后无法连接部分 Windows
  RDP 服务。不启用 TLS 1.0/1.1、RC4 或 3DES，不修改进程全局 GODEBUG。

- `protocol/nla`、`protocol/tpkt`、`core/socket.go`: 补充 CredSSP v5/v6 的
  nonce、公钥绑定哈希、MIC/TERMSRV 目标信息和 DER 分帧，兼容启用
  Encryption Oracle Remediation 的现代 Windows NLA；保留 v2-v4 降级路径。

- `grdp.go`: 引入 `Bitmap.SrcBitsPerPixel`，正确区分 15 bpp RGB555 和
  16 bpp RGB565；跳过不支持的索引色位深，检查未压缩位图长度后再翻转
  行，避免异常 RDP 数据触发越界访问。

- `plugin/rdpgfx/zgfx.go`: 拒绝超过历史窗口的匹配距离，限制匹配长度的
  leading-one 解析，避免截断压缩流导致 `bitsRemaining` 下溢或整数溢出。

- `plugin/rdpgfx/avc.go`: 在 AVC dirty-region 写入前校验 decoded buffer
  的完整区域长度，避免截断帧产生部分区域更新或越界访问。

These three changes are the relevant safety fixes carried from upstream
v0.9.12. ABGI-specific automation safe mode, display refresh controls,
graphics decode and viewer-output gates, AVC420/AVC444 recovery, input
generation handling, reconnect lifecycle, and H.264 callbacks remain local
fork behavior.
