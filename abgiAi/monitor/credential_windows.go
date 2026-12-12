//go:build windows

package monitor

import (
	"encoding/base64"
	"errors"
	"runtime"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// 使用独立的 DPAPI 附加熵，限定密文用途和当前 Windows 用户。
var keyEntropy = []byte("auto-bgi/ai-monitor/v1")

// ProtectKey 将本次输入的 Key 转换为可安全持久化的密文。
func ProtectKey(key string) (string, error) {
	key = strings.TrimSpace(key)
	if key == "" || len(key) > 8192 || strings.ContainsAny(key, "\r\n") {
		return "", errors.New("请填写有效的 AI 监控 Key")
	}
	plain := []byte(key)
	defer clear(plain)
	target := windows.DataBlob{Size: uint32(len(plain)), Data: &plain[0]}
	entropy := windows.DataBlob{Size: uint32(len(keyEntropy)), Data: &keyEntropy[0]}
	var out windows.DataBlob
	// 禁止弹出凭据窗口，异步值班表也能在当前登录用户上下文中完成保护。
	if err := windows.CryptProtectData(&target, nil, &entropy, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out); err != nil {
		return "", errors.New("Windows 无法保护 AI 监控 Key，请在当前登录用户下重新保存")
	}
	runtime.KeepAlive(plain)
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	return base64.StdEncoding.EncodeToString(unsafe.Slice(out.Data, int(out.Size))), nil
}

// unprotectKey 只在执行监控时解密，明文不会进入任务对象或接口响应。
func unprotectKey(ciphertext string) (string, error) {
	badKey := errors.New("无法读取监控 Key，请用保存时的 Windows 用户运行或重新填写密钥")
	if len(ciphertext) > 32768 {
		return "", badKey
	}
	cipher, err := base64.StdEncoding.DecodeString(ciphertext)
	if err != nil || len(cipher) == 0 {
		return "", badKey
	}
	source := windows.DataBlob{Size: uint32(len(cipher)), Data: &cipher[0]}
	entropy := windows.DataBlob{Size: uint32(len(keyEntropy)), Data: &keyEntropy[0]}
	var out windows.DataBlob
	if err := windows.CryptUnprotectData(&source, nil, &entropy, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out); err != nil {
		return "", badKey
	}
	// Go 字符串复制完成后清除系统分配的明文，再归还系统缓冲区。
	runtime.KeepAlive(cipher)
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	plain := unsafe.Slice(out.Data, int(out.Size))
	defer clear(plain)
	if len(plain) == 0 {
		return "", badKey
	}
	return string(plain), nil
}
