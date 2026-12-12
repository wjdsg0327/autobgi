package artifactscore

import (
	"bytes"
	"compress/gzip"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// 快照限制同时用于网络和磁盘输入，避免异常上游文件无限占用内存。
const (
	snapshotSchema  = 1
	maxSnapshotSize = 32 << 20
	maxFileSize     = 2 << 20
	maxRuleFiles    = 1024
)

// ruleSnapshot 保存同一提交的全部原文件及 Git 对象校验值，不依赖云崽目录结构。
type ruleSnapshot struct {
	Schema    int               `json:"schema"`
	Commit    string            `json:"commit"`
	UpdatedAt time.Time         `json:"updatedAt"`
	CheckedAt time.Time         `json:"checkedAt"`
	Files     map[string]string `json:"files"`
	Blobs     map[string]string `json:"blobs"`
}

// 固定依赖只包含圣遗物评分需要的模块，角色目录则跟随上游自动发现。
var requiredRulePaths = []string{
	"models/artis/ArtisMark.js",
	"models/artis/ArtisMarkCfg.js",
	"resources/meta-gs/artifact/artis-mark.js",
	"resources/meta-gs/artifact/extra.js",
	"resources/meta-gs/artifact/alias.js",
	"resources/meta-gs/artifact/data.json",
	"resources/meta-gs/character/data.json",
}

var characterRulePath = regexp.MustCompile(`^resources/meta-gs/character/.+/(?:artis\.js|data\.json)$`)
var gitSHA = regexp.MustCompile(`^[0-9a-f]{40}$`)

// isRulePath 明确限制允许执行和缓存的文件，拒绝路径穿越和无关脚本。
func isRulePath(name string) bool {
	if path.Clean(name) != name || strings.Contains(name, "\\") {
		return false
	}
	for _, required := range requiredRulePaths {
		if name == required {
			return true
		}
	}
	return characterRulePath.MatchString(name)
}

// gitBlobHash 使用 Git 原生对象格式，确保下载文本与固定提交中的文件逐字节相同。
func gitBlobHash(content string) string {
	hash := sha1.New()
	fmt.Fprintf(hash, "blob %d\x00", len(content))
	_, _ = io.WriteString(hash, content)
	return hex.EncodeToString(hash.Sum(nil))
}

// validateSnapshot 检查版本、必需模块和所有文件哈希，损坏缓存不会进入运行时。
func validateSnapshot(snapshot *ruleSnapshot) error {
	if snapshot.Schema != snapshotSchema || !gitSHA.MatchString(snapshot.Commit) || snapshot.UpdatedAt.IsZero() {
		return fmt.Errorf("规则快照版本或提交信息无效")
	}
	if len(snapshot.Files) < len(requiredRulePaths) || len(snapshot.Files) > maxRuleFiles || len(snapshot.Files) != len(snapshot.Blobs) {
		return fmt.Errorf("规则快照文件数量无效")
	}
	for _, required := range requiredRulePaths {
		if _, ok := snapshot.Files[required]; !ok {
			return fmt.Errorf("规则快照缺少 %s", required)
		}
	}
	total := 0
	for name, content := range snapshot.Files {
		total += len(content)
		if !isRulePath(name) || len(content) > maxFileSize || total > maxSnapshotSize {
			return fmt.Errorf("规则文件超出允许范围：%s", name)
		}
		if !gitSHA.MatchString(snapshot.Blobs[name]) || gitBlobHash(content) != snapshot.Blobs[name] {
			return fmt.Errorf("规则文件校验失败：%s", name)
		}
	}
	return nil
}

// decodeSnapshot 限制 gzip 解压后的大小，兼容内嵌资源和磁盘缓存。
func decodeSnapshot(compressed []byte) (*ruleSnapshot, error) {
	reader, err := gzip.NewReader(bytes.NewReader(compressed))
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	data, err := io.ReadAll(io.LimitReader(reader, maxSnapshotSize+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxSnapshotSize {
		return nil, fmt.Errorf("规则快照解压后过大")
	}
	var snapshot ruleSnapshot
	if err = json.Unmarshal(data, &snapshot); err != nil {
		return nil, err
	}
	if err = validateSnapshot(&snapshot); err != nil {
		return nil, err
	}
	return &snapshot, nil
}

// readSnapshotFile 在读取前限制缓存文件大小，缺失或损坏由调用层回退到内置规则。
func readSnapshotFile(name string) (*ruleSnapshot, error) {
	file, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxSnapshotSize+1))
	if err != nil || len(data) > maxSnapshotSize {
		return nil, fmt.Errorf("读取规则缓存失败或缓存过大：%v", err)
	}
	return decodeSnapshot(data)
}

// writeSnapshotFile 在同一目录写临时文件并原子替换，任何中断都保留上次完整缓存。
func writeSnapshotFile(name string, snapshot *ruleSnapshot) error {
	if err := os.MkdirAll(filepath.Dir(name), 0755); err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(name), ".miao-score-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	defer file.Close()
	writer := gzip.NewWriter(file)
	if err = json.NewEncoder(writer).Encode(snapshot); err != nil {
		_ = writer.Close()
		return err
	}
	if err = writer.Close(); err != nil {
		return err
	}
	if err = file.Sync(); err != nil {
		return err
	}
	if err = file.Close(); err != nil {
		return err
	}
	return replaceSnapshotFile(file.Name(), name)
}
