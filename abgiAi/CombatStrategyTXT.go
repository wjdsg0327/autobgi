package abgiAi

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const maxCombatStrategyTXTBytes = 128 * 1024

var (
	combatStrategyTXTMethodPattern = regexp.MustCompile(`^[\p{L}]+`)
	combatStrategyTXTRoundPattern  = regexp.MustCompile(`(?i)^round\s*\((.*)\)$`)
	combatStrategyTXTMethods       = map[string]struct{}{
		"skill": {}, "e": {}, "burst": {}, "q": {}, "attack": {},
		"charge": {}, "wait": {}, "after": {}, "ready": {}, "dash": {},
		"jump": {}, "j": {}, "walk": {}, "w": {}, "a": {}, "s": {}, "d": {},
		"check": {}, "mousedown": {}, "mouseup": {}, "click": {}, "moveby": {},
		"scroll": {}, "verticalscroll": {}, "keydown": {}, "keyup": {}, "keypress": {},
		"普攻": {}, "普通攻击": {}, "重击": {}, "等待": {}, "完成": {}, "检测": {},
		"行走": {}, "冲刺": {}, "跳跃": {},
	}
)

type combatStrategyTXTDocument struct {
	SourceFileName     string                     `json:"sourceFileName"`
	SourceText         string                     `json:"-"`
	Characters         []string                   `json:"characters"`
	Segments           []combatStrategyTXTSegment `json:"segments"`
	Comments           []combatStrategyTXTComment `json:"comments"`
	Warnings           []string                   `json:"warnings"`
	UnsupportedMethods []string                   `json:"-"`
}

type combatStrategyTXTSegment struct {
	LineNumber    int      `json:"lineNumber"`
	SegmentNumber int      `json:"segmentNumber"`
	Character     string   `json:"character"`
	Action        string   `json:"action"`
	Commands      []string `json:"commands"`
	Rounds        []int    `json:"rounds"`
}

type combatStrategyTXTComment struct {
	LineNumber int    `json:"lineNumber"`
	Text       string `json:"text"`
}

// parseCombatStrategyTXT 将 BetterGI TXT 策略整理为供模型分析的结构化数据，不解释未知动作的执行语义。
func parseCombatStrategyTXT(sourceText, sourceFileName string) (*combatStrategyTXTDocument, error) {
	if len([]byte(sourceText)) > maxCombatStrategyTXTBytes {
		return nil, fmt.Errorf("TXT 战斗策略不能超过 %d KB", maxCombatStrategyTXTBytes/1024)
	}
	if !utf8.ValidString(sourceText) {
		return nil, errors.New("TXT 战斗策略不是有效的 UTF-8 文本")
	}

	fileName, err := normalizeCombatStrategyTXTFileName(sourceFileName)
	if err != nil {
		return nil, err
	}

	sourceText = strings.TrimPrefix(sourceText, "\uFEFF")
	sourceText = strings.ReplaceAll(sourceText, "\r\n", "\n")
	sourceText = strings.ReplaceAll(sourceText, "\r", "\n")
	document := &combatStrategyTXTDocument{
		SourceFileName: fileName,
		SourceText:     sourceText,
		Characters:     make([]string, 0, 4),
		Segments:       make([]combatStrategyTXTSegment, 0),
		Comments:       make([]combatStrategyTXTComment, 0),
		Warnings:       make([]string, 0),
	}

	seenCharacters := make(map[string]struct{})
	seenCharacterLines := make(map[string]int)
	warnedDuplicateCharacters := make(map[string]struct{})
	warnedUnknownMethods := make(map[string]struct{})
	roundWarningAdded := false

	for lineIndex, rawLine := range strings.Split(sourceText, "\n") {
		lineNumber := lineIndex + 1
		line := strings.TrimSpace(rawLine)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "//") || strings.HasPrefix(line, "#") {
			document.Comments = append(document.Comments, combatStrategyTXTComment{
				LineNumber: lineNumber,
				Text:       line,
			})
			continue
		}

		line = strings.NewReplacer("（", "(", "）", ")", "，", ",").Replace(line)
		logicalLines, splitErr := splitCombatStrategyTXTTopLevel(line, ';', lineNumber, "逻辑行")
		if splitErr != nil {
			return nil, splitErr
		}
		for _, logicalLine := range logicalLines {
			character, actionText, fieldErr := splitCombatStrategyTXTCharacter(logicalLine, lineNumber)
			if fieldErr != nil {
				return nil, fieldErr
			}

			if firstLine, exists := seenCharacterLines[character]; exists {
				if _, warned := warnedDuplicateCharacters[character]; !warned {
					document.Warnings = append(document.Warnings, fmt.Sprintf(
						"角色「%s」存在重复策略行（首次位于第 %d 行，再次位于第 %d 行），已按原顺序保留且未合并",
						character,
						firstLine,
						lineNumber,
					))
					warnedDuplicateCharacters[character] = struct{}{}
				}
			} else {
				seenCharacterLines[character] = lineNumber
			}
			if _, exists := seenCharacters[character]; !exists {
				seenCharacters[character] = struct{}{}
				document.Characters = append(document.Characters, character)
			}

			segments, segmentErr := splitCombatStrategyTXTTopLevel(actionText, '|', lineNumber, "动作段")
			if segmentErr != nil {
				return nil, segmentErr
			}
			for segmentIndex, segmentText := range segments {
				commands, commandErr := splitCombatStrategyTXTTopLevel(segmentText, ',', lineNumber, "动作指令")
				if commandErr != nil {
					return nil, commandErr
				}

				rounds := make([]int, 0)
				if matches := combatStrategyTXTRoundPattern.FindStringSubmatch(commands[0]); len(matches) == 2 {
					rounds, commandErr = parseCombatStrategyTXTRounds(matches[1], lineNumber)
					if commandErr != nil {
						return nil, commandErr
					}
					commands = commands[1:]
					if len(commands) == 0 {
						return nil, fmt.Errorf("第 %d 行第 %d 个动作段的 round(...) 后缺少动作指令", lineNumber, segmentIndex+1)
					}
					if !roundWarningAdded {
						document.Warnings = append(document.Warnings, "TXT 中的 round(...) 回合限制已解析；转换 JSON 时需要用条件表达式保持相同回合语义")
						roundWarningAdded = true
					}
				}

				for _, command := range commands {
					methodMatch := combatStrategyTXTMethodPattern.FindString(command)
					if methodMatch == "" {
						warningKey := "\x00" + command
						document.UnsupportedMethods = appendUniqueCombatStrategyTXTMethod(document.UnsupportedMethods, command)
						if _, warned := warnedUnknownMethods[warningKey]; !warned {
							document.Warnings = append(document.Warnings, fmt.Sprintf(
								"第 %d 行的指令「%s」无法识别方法名，转换时需要确认 BetterGI 语法",
								lineNumber,
								command,
							))
							warnedUnknownMethods[warningKey] = struct{}{}
						}
						continue
					}

					method := strings.ToLower(methodMatch)
					if _, known := combatStrategyTXTMethods[method]; known {
						continue
					}
					document.UnsupportedMethods = appendUniqueCombatStrategyTXTMethod(document.UnsupportedMethods, methodMatch)
					if _, warned := warnedUnknownMethods[method]; warned {
						continue
					}
					document.Warnings = append(document.Warnings, fmt.Sprintf(
						"TXT 包含 JSON 校验器尚不支持的指令方法「%s」，转换时需要确认兼容性",
						methodMatch,
					))
					warnedUnknownMethods[method] = struct{}{}
				}

				document.Segments = append(document.Segments, combatStrategyTXTSegment{
					LineNumber:    lineNumber,
					SegmentNumber: segmentIndex + 1,
					Character:     character,
					Action:        strings.Join(commands, ","),
					Commands:      append([]string(nil), commands...),
					Rounds:        rounds,
				})
			}
		}
	}

	if len(document.Segments) == 0 {
		return nil, errors.New("TXT 战斗策略没有有效动作")
	}
	return document, nil
}

func appendUniqueCombatStrategyTXTMethod(methods []string, method string) []string {
	method = strings.TrimSpace(method)
	if method == "" {
		return methods
	}
	for _, existing := range methods {
		if existing == method {
			return methods
		}
	}
	return append(methods, method)
}

func normalizeCombatStrategyTXTFileName(sourceFileName string) (string, error) {
	fileName := strings.TrimSpace(sourceFileName)
	if fileName == "" {
		return "", nil
	}
	fileName = filepath.Base(fileName)
	if utf8.RuneCountInString(fileName) > 200 {
		return "", errors.New("TXT 战斗策略来源文件名不能超过 200 个字符")
	}
	for _, char := range fileName {
		if unicode.IsControl(char) {
			return "", errors.New("TXT 战斗策略来源文件名不能包含控制字符")
		}
	}
	return fileName, nil
}

// splitCombatStrategyTXTTopLevel 只在括号外拆分分隔符，并统一检查空项和括号结构。
func splitCombatStrategyTXTTopLevel(value string, separator rune, lineNumber int, itemName string) ([]string, error) {
	items := make([]string, 0, 2)
	var current strings.Builder
	depth := 0
	for _, char := range strings.TrimSpace(value) {
		switch char {
		case '(':
			depth++
			if depth > 1 {
				return nil, fmt.Errorf("第 %d 行存在不支持的嵌套括号", lineNumber)
			}
		case ')':
			depth--
			if depth < 0 {
				return nil, fmt.Errorf("第 %d 行括号不配对", lineNumber)
			}
		}
		if char == separator && depth == 0 {
			item := strings.TrimSpace(current.String())
			if item == "" {
				return nil, fmt.Errorf("第 %d 行存在空%s", lineNumber, itemName)
			}
			items = append(items, item)
			current.Reset()
			continue
		}
		current.WriteRune(char)
	}
	if depth != 0 {
		return nil, fmt.Errorf("第 %d 行括号不配对", lineNumber)
	}
	item := strings.TrimSpace(current.String())
	if item == "" {
		return nil, fmt.Errorf("第 %d 行存在空%s", lineNumber, itemName)
	}
	return append(items, item), nil
}

func splitCombatStrategyTXTCharacter(logicalLine string, lineNumber int) (string, string, error) {
	depth := 0
	for index, char := range logicalLine {
		switch char {
		case '(':
			depth++
		case ')':
			depth--
		}
		if depth != 0 || !unicode.IsSpace(char) {
			continue
		}

		character := strings.TrimSpace(logicalLine[:index])
		action := strings.TrimSpace(logicalLine[index:])
		if character == "" {
			return "", "", fmt.Errorf("第 %d 行缺少角色名", lineNumber)
		}
		if action == "" {
			return "", "", fmt.Errorf("第 %d 行角色「%s」缺少动作指令", lineNumber, character)
		}
		return character, action, nil
	}

	if strings.TrimSpace(logicalLine) == "" {
		return "", "", fmt.Errorf("第 %d 行缺少角色名和动作指令", lineNumber)
	}
	return "", "", fmt.Errorf("第 %d 行缺少角色名与动作指令之间的空白分隔", lineNumber)
}

func parseCombatStrategyTXTRounds(value string, lineNumber int) ([]int, error) {
	parts := strings.Split(value, ",")
	roundSet := make(map[int]struct{})
	for _, rawPart := range parts {
		part := strings.TrimSpace(rawPart)
		if part == "" {
			return nil, fmt.Errorf("第 %d 行的 round(...) 包含空回合项", lineNumber)
		}

		rangeParts := strings.Split(part, "-")
		switch len(rangeParts) {
		case 1:
			round, err := parseCombatStrategyTXTPositiveRound(rangeParts[0], lineNumber)
			if err != nil {
				return nil, err
			}
			roundSet[round] = struct{}{}
		case 2:
			start, err := parseCombatStrategyTXTPositiveRound(rangeParts[0], lineNumber)
			if err != nil {
				return nil, err
			}
			end, err := parseCombatStrategyTXTPositiveRound(rangeParts[1], lineNumber)
			if err != nil {
				return nil, err
			}
			if start > end {
				return nil, fmt.Errorf("第 %d 行的 round(...) 回合范围 %s 起点不能大于终点", lineNumber, part)
			}
			if end-start > maxCombatStrategyTXTBytes {
				return nil, fmt.Errorf("第 %d 行的 round(...) 回合范围 %s 过大", lineNumber, part)
			}
			for round := start; ; round++ {
				roundSet[round] = struct{}{}
				if round == end {
					break
				}
			}
		default:
			return nil, fmt.Errorf("第 %d 行的 round(...) 回合项 %q 格式错误", lineNumber, part)
		}
	}
	if len(roundSet) == 0 {
		return nil, fmt.Errorf("第 %d 行的 round(...) 必须指定至少一个正整数回合", lineNumber)
	}

	rounds := make([]int, 0, len(roundSet))
	for round := range roundSet {
		rounds = append(rounds, round)
	}
	sort.Ints(rounds)
	return rounds, nil
}

func parseCombatStrategyTXTPositiveRound(value string, lineNumber int) (int, error) {
	roundText := strings.TrimSpace(value)
	round, err := strconv.Atoi(roundText)
	if err != nil || round <= 0 {
		return 0, fmt.Errorf("第 %d 行的 round(...) 只能使用正整数或正整数范围，收到 %q", lineNumber, roundText)
	}
	return round, nil
}
