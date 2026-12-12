//go:build !windows

package store

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"io"
	"os"
	"path/filepath"
)

// portableProtector 为跨平台运行提供加密替代；Windows 版本从不使用此本地密钥。
type portableProtector struct{ aead cipher.AEAD }

// NewProtector 使用用户独占的 0600 文件存放 AES 密钥，不将节点凭据降级为明文。
func NewProtector(dataDir string) (Protector, error) {
	keyPath := filepath.Join(dataDir, "credential.key")
	key, err := os.ReadFile(keyPath)
	if errors.Is(err, os.ErrNotExist) {
		key = make([]byte, 32)
		if _, err = rand.Read(key); err != nil {
			return nil, err
		}
		file, createErr := os.OpenFile(keyPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if errors.Is(createErr, os.ErrExist) {
			key, err = os.ReadFile(keyPath)
		} else if createErr != nil {
			return nil, createErr
		} else {
			_, err = file.Write(key)
			if err == nil {
				err = file.Sync()
			}
			closeErr := file.Close()
			if err == nil {
				err = closeErr
			}
			if err != nil {
				os.Remove(keyPath)
				return nil, err
			}
		}
	}
	if err != nil {
		return nil, err
	}
	defer clear(key)
	info, err := os.Stat(keyPath)
	if err != nil {
		return nil, err
	}
	if info.Mode().Perm()&0077 != 0 {
		return nil, errors.New("凭据密钥文件必须仅允许当前用户读写")
	}
	if len(key) != 32 {
		return nil, errors.New("凭据密钥文件格式无效")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return portableProtector{aead: aead}, nil
}

// Protect 每次生成随机 nonce，避免同一凭据保存两次产生相同密文。
func (p portableProtector) Protect(plain []byte) ([]byte, error) {
	nonce := make([]byte, p.aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	return p.aead.Seal(nonce, nonce, plain, []byte("ABGI-teamClient-v1")), nil
}

// Unprotect 依赖 GCM 完整性校验，篡改文件不会得到看似有效的错误密钥。
func (p portableProtector) Unprotect(data []byte) ([]byte, error) {
	n := p.aead.NonceSize()
	if len(data) < n+p.aead.Overhead() {
		return nil, errors.New("凭据密文长度无效")
	}
	return p.aead.Open(nil, data[:n], data[n:], []byte("ABGI-teamClient-v1"))
}
