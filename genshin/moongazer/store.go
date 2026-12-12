// Package moongazer 以只读方式展示望月 SQLite 数据，按用户操作管理本机望月客户端。
package moongazer

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	_ "github.com/mattn/go-sqlite3"
)

// Store 只连接望月已有的数据文件。每次读取都可以看到客户端已提交的 WAL 数据。
type Store struct {
	db      *sql.DB
	tables  map[string]tableColumns
	Path    string
	Version int
}

const dbName = "moongazer.db"
const appID = "io.github.capybara-sea.moongazer"

// 首次运行前可以没有数据库；已存在但无法读取的数据库仍应报告具体错误。
var errDatabaseMissing = errors.New("未找到望月数据库，请确认项目目录包含 Moongazer.exe，并已在望月客户端保存数据")

// Open 从望月项目目录定位数据库，兼容已保存的数据目录和文件路径；留空时自动查找。
func Open(ctx context.Context, location string) (*Store, error) {
	path, err := databasePath(location)
	if err != nil {
		return nil, err
	}
	// URL 编码保留路径中的空格、中文、# 和问号；不使用会忽略 WAL 的 immutable 模式。
	name := filepath.ToSlash(path)
	if runtime.GOOS == "windows" {
		name = "/" + name
	}
	dsn := url.URL{Scheme: "file", Path: name, RawQuery: "mode=ro&_query_only=1&_busy_timeout=5000"}
	db, err := sql.Open("sqlite3", dsn.String())
	if err != nil {
		return nil, fmt.Errorf("打开望月数据库失败：%w", err)
	}
	db.SetMaxOpenConns(1)
	store := &Store{db: db, Path: path}
	// 按客户端已提交的表结构识别望月库，版本号只供页面展示。
	if err := store.readSchema(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return store, nil
}

// Close 释放本次查询占用的数据库连接。
func (s *Store) Close() error { return s.db.Close() }

// localPath 仅接受 ABGI 所在电脑上的绝对路径，避免将网页传入的网络共享或设备名作为数据文件访问。
func localPath(path string) bool {
	return filepath.IsAbs(path) && !strings.HasPrefix(filepath.ToSlash(path), "//")
}

// databasePath 支持明确选择数据源，以及安装版设置中记录的迁移位置。
func databasePath(location string) (string, error) {
	location = strings.TrimSpace(location)
	var candidates []string
	if location != "" {
		if !localPath(location) {
			return "", errors.New("请填写 ABGI 所在电脑上望月项目目录的绝对路径")
		}
		path := filepath.Clean(location)
		if strings.EqualFold(filepath.Base(path), "Moongazer.exe") {
			path = filepath.Dir(path)
		}
		switch {
		case strings.EqualFold(filepath.Base(path), dbName):
			candidates = []string{path}
		case regularFile(filepath.Join(path, "Moongazer.exe")):
			// 客户端有 portable 标记时才在程序旁写入；已安装的 EXE 使用同一账户的安装版配置。
			if regularFile(filepath.Join(path, "portable")) {
				candidates = []string{filepath.Join(path, "app-data", dbName)}
			} else if installed := installedDatabase(); installed != "" {
				candidates = []string{installed}
			}
		default:
			candidates = []string{filepath.Join(path, dbName), filepath.Join(path, "app-data", dbName)}
		}
	} else {
		// 从用户提供的便携版惯用位置开始，再读取望月安装版的目录指针和默认目录。
		if user, err := os.UserHomeDir(); err == nil {
			dir := filepath.Join(user, "Downloads", "Moongazer")
			if !regularFile(filepath.Join(dir, "Moongazer.exe")) || regularFile(filepath.Join(dir, "portable")) {
				candidates = append(candidates, filepath.Join(dir, "app-data", dbName))
			}
		}
		if installed := installedDatabase(); installed != "" {
			candidates = append(candidates, installed)
		}
	}
	// Stat 不会创建文件；只把已经存在的普通文件交给 SQLite。
	for _, path := range candidates {
		info, err := os.Stat(path)
		if err == nil && info.Mode().IsRegular() {
			return path, nil
		}
		if err == nil {
			return "", fmt.Errorf("望月数据库路径不是普通文件：%s", path)
		}
		if err != nil && !os.IsNotExist(err) {
			return "", fmt.Errorf("无法访问望月数据库：%w", err)
		}
	}
	return "", errDatabaseMissing
}

// projectDirectory 给设置页返回可用于下次连接的目录。旧版可保存数据库文件或 app-data，
// 只有从目录再次定位到同一个数据库时才迁移，避免多份便携库之间误切换。
func (s *Store) projectDirectory(location string) string {
	location = strings.TrimSpace(location)
	dir := filepath.Clean(location)
	switch {
	case location == "", strings.EqualFold(filepath.Base(dir), dbName):
		dir = filepath.Dir(s.Path)
	case strings.EqualFold(filepath.Base(dir), "Moongazer.exe"):
		return filepath.Dir(dir)
	case !strings.EqualFold(filepath.Base(dir), "app-data"):
		return dir
	}
	// 同一文件可能经由大小写不同的 Windows 路径打开。
	matches := func(candidate string) bool {
		path, err := databasePath(candidate)
		if err != nil {
			return false
		}
		if path == s.Path {
			return true
		}
		found, err := os.Stat(path)
		opened, openErr := os.Stat(s.Path)
		return err == nil && openErr == nil && os.SameFile(found, opened)
	}
	if strings.EqualFold(filepath.Base(dir), "app-data") {
		parent := filepath.Dir(dir)
		if matches(parent) {
			return parent
		}
	}
	if location != "" && matches(dir) {
		return dir
	}
	return ""
}

// installedDatabase 以望月安装版的目录指针为准，防止自定义目录暂不可用时显示旧位置的账号。
func installedDatabase() string {
	if roaming := os.Getenv("APPDATA"); roaming != "" {
		pointer, _ := os.ReadFile(filepath.Join(roaming, appID, "data-location"))
		if dir := strings.TrimSpace(string(pointer)); filepath.IsAbs(dir) {
			if !localPath(dir) {
				return ""
			}
			return filepath.Join(dir, dbName)
		}
	}
	if local := os.Getenv("LOCALAPPDATA"); local != "" {
		return filepath.Join(local, appID, dbName)
	}
	return ""
}

// regularFile 与望月检查程序和 portable 标记的 is_file 语义一致。
func regularFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}
