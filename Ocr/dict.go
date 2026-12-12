package Ocr

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

type inferenceConfig struct {
	PostProcess struct {
		// CharacterDict 的数组下标必须与识别模型的输出类别保持一致，
		// 因此即使某个元素是空字符串也不能跳过。
		CharacterDict []string `yaml:"character_dict"`
	} `yaml:"PostProcess"`
}

// ensureDictFile 确保 OCR 字典存在，并返回字典的绝对路径。
// 如果 dictPath 已存在则直接复用；否则从 inferenceYML 的
// PostProcess.character_dict 中读取字符并生成字典文件。
func ensureDictFile(inferenceYML, dictPath string) (string, error) {
	// ONNX Runtime 在 Windows 下使用相对路径可能加载到错误的同名文件，
	// 因此这里统一将字典路径转换为绝对路径。
	absDictPath, err := filepath.Abs(dictPath)
	if err != nil {
		return "", fmt.Errorf("获取字典绝对路径失败: %w", err)
	}

	// 已有字典时不重复生成，既减少启动开销，也避免覆盖人工调整过的字典。
	info, err := os.Stat(absDictPath)
	if err == nil {
		if info.IsDir() {
			return "", fmt.Errorf("字典路径是目录: %s", absDictPath)
		}
		return absDictPath, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("检查字典失败: %w", err)
	}

	// inference.yml 内嵌了 PP-OCRv6 识别模型使用的字符表。
	ymlData, err := os.ReadFile(inferenceYML)
	if err != nil {
		return "", fmt.Errorf("读取 inference.yml 失败: %w", err)
	}

	var config inferenceConfig
	if err := yaml.Unmarshal(ymlData, &config); err != nil {
		return "", fmt.Errorf("解析 inference.yml 失败: %w", err)
	}
	if len(config.PostProcess.CharacterDict) == 0 {
		return "", errors.New("inference.yml 中没有 PostProcess.character_dict")
	}

	// 每个数组元素占一行。空字符串同样写成空行，以保证后续字符的
	// 类别索引不会前移。
	var content strings.Builder
	for i, character := range config.PostProcess.CharacterDict {
		if strings.ContainsAny(character, "\r\n") {
			return "", fmt.Errorf("character_dict[%d] 包含换行符", i)
		}
		content.WriteString(character)
		content.WriteByte('\n')
	}
	// PP-OCRv6 的类别顺序为：CTC blank + character_dict + space。
	// blank 由 CTC 解码器隐式处理，dict.txt 只需在最后补一个空格字符。
	content.WriteString(" \n")

	// 先写入同目录临时文件，再重命名为正式字典，防止程序中断后
	// 留下内容不完整但下次启动会被误认为有效的 dict.txt。
	tempFile, err := os.CreateTemp(filepath.Dir(absDictPath), ".dict-*.tmp")
	if err != nil {
		return "", fmt.Errorf("创建字典临时文件失败: %w", err)
	}
	tempPath := tempFile.Name()
	defer os.Remove(tempPath) // 重命名成功后路径已不存在，此处删除不会产生影响。

	if _, err := tempFile.WriteString(content.String()); err != nil {
		tempFile.Close()
		return "", fmt.Errorf("写入字典失败: %w", err)
	}
	if err := tempFile.Close(); err != nil {
		return "", fmt.Errorf("关闭字典临时文件失败: %w", err)
	}
	if err := os.Rename(tempPath, absDictPath); err != nil {
		return "", fmt.Errorf("保存字典失败: %w", err)
	}

	return absDictPath, nil
}
