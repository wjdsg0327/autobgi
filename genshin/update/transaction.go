package genshinupdate

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

const transactionName = ".abgi-update-transaction.json"

// transaction survives process termination and pins recovery to the interrupted build.
// It is removed only after all verified files, deletions and config.ini are committed.
type transaction struct {
	TargetVersion  string   `json:"targetVersion"`
	Region         Region   `json:"region"`
	VoiceLanguages []string `json:"voiceLanguages"`
	Deletions      []string `json:"deletions"`
}

// RecoveryRequired is an offline, fail-closed launch guard. An unreadable or
// malformed marker also requires recovery; the version marker alone is insufficient.
func RecoveryRequired(opts Options) bool {
	dir := opts.GameDir
	if opts.GameExe != "" {
		exe := opts.GameExe
		if !filepath.IsAbs(exe) && dir != "" {
			exe = filepath.Join(dir, exe)
		}
		dir = filepath.Dir(exe)
	}
	if dir == "" {
		return false
	}
	_, err := os.Lstat(filepath.Join(dir, transactionName))
	return !os.IsNotExist(err)
}

func readTransaction(root string) (*transaction, error) {
	path, err := safePath(root, transactionName)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var txn transaction
	if err = json.Unmarshal(data, &txn); err != nil {
		return nil, fmt.Errorf("读取更新事务标记: %w", err)
	}
	if !validVersion(txn.TargetVersion) || (txn.Region != RegionCN && txn.Region != RegionGlobal && txn.Region != RegionBilibili) {
		return nil, fmt.Errorf("更新事务标记无效，需要恢复，不能启动游戏")
	}
	return &txn, nil
}

func writeTransaction(root string, txn transaction) error {
	path, err := safePath(root, transactionName)
	if err != nil {
		return err
	}
	data, err := json.Marshal(txn)
	if err != nil {
		return err
	}
	return atomicWrite(path, data)
}
