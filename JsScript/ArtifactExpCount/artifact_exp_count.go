package ArtifactExpCount

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const defaultAccountFile = "默认账户.txt"

type Record struct {
	Data string
	Cl   string
	Num  string
}

func List(betterGIAddress string) ([]Record, error) {
	filename := filepath.Join(
		betterGIAddress,
		"User",
		"JsScript",
		"ArtifactExpCount",
		"assets",
		defaultAccountFile,
	)

	file, err := os.Open(filename)
	if err != nil {
		return nil, fmt.Errorf("打开圣遗物经验瓶统计文件失败: %w", err)
	}
	defer file.Close()

	return Parse(file)
}

func Parse(r io.Reader) ([]Record, error) {
	var records []Record
	scanner := bufio.NewScanner(r)

	for scanner.Scan() {
		record, ok := parseLine(scanner.Text())
		if ok {
			records = append(records, record)
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("读取圣遗物经验瓶统计文件失败: %w", err)
	}

	return records, nil
}

func parseLine(line string) (Record, bool) {
	line = strings.TrimSpace(line)
	line = strings.TrimPrefix(line, "时间:")

	parts := strings.SplitN(line, "-", 3)
	if len(parts) != 3 {
		return Record{}, false
	}

	name := strings.TrimSpace(parts[1])
	if name != "小经验瓶" && name != "大经验瓶" {
		return Record{}, false
	}

	date, err := time.Parse("2006/01/02 15:04:05", strings.TrimSpace(parts[0]))
	if err != nil {
		return Record{}, false
	}

	num := strings.TrimSpace(parts[2])
	if _, err := strconv.ParseUint(num, 10, 64); err != nil {
		return Record{}, false
	}

	return Record{
		Data: date.Format("2006/1/2 15:04:05"),
		Cl:   name,
		Num:  num,
	}, true
}
