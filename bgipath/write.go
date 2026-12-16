package bgipath

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// writeLocks 按规范化后的路径保存文件写入锁。
var writeLocks sync.Map

// lockForWrite 获取忽略大小写的规范化路径对应的写入锁。
func lockForWrite(path string) *sync.Mutex {
	key := strings.ToLower(filepath.Clean(path))
	lock, _ := writeLocks.LoadOrStore(key, &sync.Mutex{})
	return lock.(*sync.Mutex)
}

// atomicWrite 在同目录临时文件中完整写入并同步后再替换目标文件。
func atomicWrite(path string, data []byte, perm os.FileMode) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".bgipath-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if err = f.Chmod(perm); err == nil {
		_, err = f.Write(data)
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(tmp, path)
}
