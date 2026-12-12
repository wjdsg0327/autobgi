package BagScan

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// latestScanBlock 保留完整扫描块，先按扫描时间选择，再判断其中是否有有效库存。
type latestScanBlock struct {
	time    time.Time
	content string
}

// Snapshot 保留最新扫描的身份信息，即使本次没有有效物品也不会丢失扫描时间。
type Snapshot struct {
	Records []Record `json:"records"`
	ID      string   `json:"id"`
	Time    string   `json:"time"`
	// UnknownMaterials 仅供内部库存判断，旧接口仍返回其原有的有效记录集合。
	UnknownMaterials map[string]bool `json:"-"`
}

// Latest 读取默认账户真正最新的一次扫描，最新扫描没有有效材料时也不回退历史库存。
func Latest(betterGIAddress string) ([]Record, error) {
	accounts, err := Accounts(betterGIAddress)
	if err != nil {
		return nil, err
	}
	account := DefaultAccount(accounts)
	if account == nil {
		return make([]Record, 0), nil
	}
	return LatestAccount(betterGIAddress, *account)
}

// LatestAccount 保持旧接口，只返回指定账户最新扫描的有效物品。
func LatestAccount(betterGIAddress, account string) ([]Record, error) {
	snapshot, err := LatestSnapshotAccount(betterGIAddress, account)
	if err != nil {
		return nil, err
	}
	return snapshot.Records, nil
}

// LatestSnapshotAccount 只在指定账户的两份文本中选择最新扫描，同一时间优先历史文件。
func LatestSnapshotAccount(betterGIAddress, account string) (Snapshot, error) {
	recordDir, err := accountRecordDirectory(betterGIAddress, account)
	if err != nil {
		return Snapshot{}, err
	}
	var latest *latestScanBlock
	for _, name := range []string{historyRecordName, latestRecordName} {
		content, err := readRecordFile(filepath.Join(recordDir, name))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return Snapshot{}, err
		}
		block, err := newestScanBlock(content)
		if err != nil {
			return Snapshot{}, fmt.Errorf("分析背包扫描记录 %s 失败: %w", name, err)
		}
		if block != nil && (latest == nil || block.time.After(latest.time)) {
			latest = block
		}
	}
	if latest == nil {
		// 账户已有记录文件但尚未生成扫描块时，仍提供稳定标识用于临时人工补录。
		return Snapshot{Records: make([]Record, 0), ID: scanSnapshotID(account, nil)}, nil
	}
	unknown := make(map[string]bool)
	records, err := parseRecords(strings.NewReader(latest.content), unknown)
	if err != nil {
		return Snapshot{}, err
	}
	return Snapshot{
		Records:          records,
		ID:               scanSnapshotID(account, latest),
		Time:             latest.time.Format("2006-01-02 15:04:05"),
		UnknownMaterials: unknown,
	}, nil
}

// scanSnapshotID 用账户、正文时间和规范化内容生成指纹，不受历史包装头与换行风格影响。
func scanSnapshotID(account string, block *latestScanBlock) string {
	var content strings.Builder
	content.WriteString(account)
	content.WriteByte(0)
	if block == nil {
		content.WriteString("no-scan")
	} else {
		content.WriteString(block.time.Format("2006-01-02 15:04:05"))
		content.WriteByte(0)
		for _, rawLine := range strings.Split(block.content, "\n") {
			line := normalizeLine(rawLine)
			if line == "" || historyHeaderPattern.MatchString(line) || timestampLinePattern.MatchString(line) {
				continue
			}
			content.WriteString(line)
			content.WriteByte('\n')
		}
	}
	digest := sha256.Sum256([]byte(content.String()))
	return hex.EncodeToString(digest[:])
}

// newestScanBlock 按扫描头和正文时间拆分记录，空材料块同样参与最新时间比较。
func newestScanBlock(content []byte) (*latestScanBlock, error) {
	var newest *latestScanBlock
	var block strings.Builder
	currentTime := ""
	awaitingBodyTime := false
	// 正文时间可覆盖历史头时间；只有完整块边界确定后才参与比较。
	finishBlock := func() error {
		if currentTime == "" {
			return nil
		}
		parsed, err := time.ParseInLocation("2006-1-2 15:04:05", currentTime, time.Local)
		if err != nil {
			return fmt.Errorf("扫描时间不合法 %s: %w", currentTime, err)
		}
		if newest == nil || parsed.After(newest.time) {
			newest = &latestScanBlock{time: parsed, content: block.String()}
		}
		return nil
	}
	scanner := bufio.NewScanner(bytes.NewReader(content))
	scanner.Buffer(make([]byte, 64*1024), maxRecordLineSize)
	lineNumber := 0
	for scanner.Scan() {
		lineNumber++
		if lineNumber > maxRecordLines {
			return nil, fmt.Errorf("记录行数超过上限 %d", maxRecordLines)
		}
		line := normalizeLine(scanner.Text())
		if matches := historyHeaderPattern.FindStringSubmatch(line); len(matches) == 2 {
			if err := finishBlock(); err != nil {
				return nil, err
			}
			block.Reset()
			currentTime, awaitingBodyTime = matches[1], true
		} else if matches := timestampLinePattern.FindStringSubmatch(line); len(matches) == 2 {
			if !awaitingBodyTime {
				if err := finishBlock(); err != nil {
					return nil, err
				}
				block.Reset()
			}
			currentTime, awaitingBodyTime = matches[1], false
		}
		if currentTime != "" {
			block.WriteString(line)
			block.WriteByte('\n')
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("读取背包扫描记录失败: %w", err)
	}
	if err := finishBlock(); err != nil {
		return nil, err
	}
	return newest, nil
}
