package OneRemote

import (
	"encoding/base64"
	"fmt"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

var dpapiEntropy = []byte("auto-bgi/one-remote/v1")

func protectPassword(password string) (string, error) {
	if password == "" {
		return "", nil
	}

	plain := []byte(password)
	defer zeroBytes(plain)
	in := dataBlob(plain)
	entropy := dataBlob(dpapiEntropy)
	var out windows.DataBlob
	if err := windows.CryptProtectData(&in, nil, &entropy, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out); err != nil {
		return "", fmt.Errorf("DPAPI 加密失败: %w", err)
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))

	protected := append([]byte(nil), unsafe.Slice(out.Data, int(out.Size))...)
	runtime.KeepAlive(plain)
	return base64.StdEncoding.EncodeToString(protected), nil
}

func unprotectPassword(ciphertext string) (string, error) {
	if ciphertext == "" {
		return "", nil
	}

	protected, err := base64.StdEncoding.DecodeString(ciphertext)
	if err != nil {
		return "", fmt.Errorf("密码密文格式错误: %w", err)
	}
	defer zeroBytes(protected)
	in := dataBlob(protected)
	entropy := dataBlob(dpapiEntropy)
	var out windows.DataBlob
	if err := windows.CryptUnprotectData(&in, nil, &entropy, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out); err != nil {
		return "", fmt.Errorf("DPAPI 解密失败，请确认 ABGI 由保存密码时的 Windows 用户运行: %w", err)
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))

	plain := append([]byte(nil), unsafe.Slice(out.Data, int(out.Size))...)
	defer zeroBytes(plain)
	return string(plain), nil
}

func dataBlob(data []byte) windows.DataBlob {
	if len(data) == 0 {
		return windows.DataBlob{}
	}
	return windows.DataBlob{Size: uint32(len(data)), Data: &data[0]}
}

func zeroBytes(data []byte) {
	for i := range data {
		data[i] = 0
	}
}
