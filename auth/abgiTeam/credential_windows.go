package abgiTeam

import (
	"encoding/base64"
	"fmt"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

type WindowsCredentialProtector struct{}

var abgiTeamEntropy = []byte("auto-bgi/abgi-team/v1")

func (WindowsCredentialProtector) Protect(secret string) (string, error) {
	if secret == "" {
		return "", nil
	}
	plain := []byte(secret)
	defer zeroSecretBytes(plain)
	in := secretDataBlob(plain)
	entropy := secretDataBlob(abgiTeamEntropy)
	var out windows.DataBlob
	if err := windows.CryptProtectData(&in, nil, &entropy, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out); err != nil {
		return "", fmt.Errorf("DPAPI 加密团酱密钥失败: %w", err)
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	protected := append([]byte(nil), unsafe.Slice(out.Data, int(out.Size))...)
	runtime.KeepAlive(plain)
	return base64.StdEncoding.EncodeToString(protected), nil
}

func (WindowsCredentialProtector) Unprotect(ciphertext string) (string, error) {
	if ciphertext == "" {
		return "", nil
	}
	protected, err := base64.StdEncoding.DecodeString(ciphertext)
	if err != nil {
		return "", fmt.Errorf("团酱密钥密文格式错误: %w", err)
	}
	defer zeroSecretBytes(protected)
	in := secretDataBlob(protected)
	entropy := secretDataBlob(abgiTeamEntropy)
	var out windows.DataBlob
	if err := windows.CryptUnprotectData(&in, nil, &entropy, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out); err != nil {
		return "", fmt.Errorf("DPAPI 解密团酱密钥失败: %w", err)
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	plain := append([]byte(nil), unsafe.Slice(out.Data, int(out.Size))...)
	defer zeroSecretBytes(plain)
	return string(plain), nil
}

func secretDataBlob(data []byte) windows.DataBlob {
	if len(data) == 0 {
		return windows.DataBlob{}
	}
	return windows.DataBlob{Size: uint32(len(data)), Data: &data[0]}
}

func zeroSecretBytes(data []byte) {
	for i := range data {
		data[i] = 0
	}
}
