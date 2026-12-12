package SessionActions

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf16"

	"auto-bgi/genshin/sessiontask"
)

type fileStat func(string) (os.FileInfo, error)

func ValidateTemplate(input TemplateInput) (TemplateInput, error) {
	return validateTemplate(input, os.Stat)
}

func validateTemplate(input TemplateInput, stat fileStat) (TemplateInput, error) {
	input.Name = strings.TrimSpace(input.Name)
	input.Description = strings.TrimSpace(input.Description)
	input.Kind = strings.TrimSpace(input.Kind)
	input.ExecutablePath = strings.TrimSpace(input.ExecutablePath)
	input.WorkingDirectory = strings.TrimSpace(input.WorkingDirectory)
	if input.Kind == "" {
		input.Kind = KindCustom
	}
	if input.Name == "" || len(input.Name) > 128 {
		return TemplateInput{}, fmt.Errorf("%w: name must be 1-128 characters", ErrInvalidTemplate)
	}
	if len(input.Description) > 512 {
		return TemplateInput{}, fmt.Errorf("%w: description is too long", ErrInvalidTemplate)
	}
	path, err := validateLocalPath(input.ExecutablePath, false, stat)
	if err != nil {
		return TemplateInput{}, err
	}
	if !strings.EqualFold(filepath.Ext(path), ".exe") {
		return TemplateInput{}, fmt.Errorf("%w: executablePath must name an .exe file", ErrInvalidTemplate)
	}
	input.ExecutablePath = path
	if input.WorkingDirectory == "" {
		input.WorkingDirectory = filepath.Dir(path)
	} else {
		dir, err := validateLocalPath(input.WorkingDirectory, true, stat)
		if err != nil {
			return TemplateInput{}, err
		}
		input.WorkingDirectory = dir
	}
	switch input.Kind {
	case KindCustom:
		input.OneDragonName, input.GroupNames = "", nil
		if input.Arguments == nil {
			input.Arguments = []string{}
		}
	case sessiontask.OneDragon, sessiontask.ContinueOneDragon, sessiontask.Groups:
		if !strings.EqualFold(filepath.Base(path), "BetterGI.exe") || len(input.Arguments) != 0 {
			return TemplateInput{}, fmt.Errorf("%w: BetterGI 任务必须指向 BetterGI.exe，且不能填写命令行参数", ErrInvalidTemplate)
		}
		input.OneDragonName, input.GroupNames, err = sessiontask.NormalizeTargets(input.Kind, input.OneDragonName, input.GroupNames)
		if err != nil { return TemplateInput{}, fmt.Errorf("%w: %v", ErrInvalidTemplate, err) }
		input.Arguments = []string{}
	default:
		return TemplateInput{}, fmt.Errorf("%w: kind must be custom, bgiOneDragon, bgiOneDragonContinue or bgiGroups", ErrInvalidTemplate)
	}
	return input, validateArguments(input.Arguments)
}

func validateArguments(args []string) error {
	if len(args) > 128 { return fmt.Errorf("%w: 参数过多", ErrInvalidTemplate) }
	for _, arg := range args {
		if strings.ContainsRune(arg, 0) { return fmt.Errorf("%w: 参数包含空字符", ErrInvalidTemplate) }
	}
	if len(utf16.Encode([]rune(JoinWindowsArgs(args)))) > 32767 { return fmt.Errorf("%w: 参数超过 Windows 命令行长度限制", ErrInvalidTemplate) }
	return nil
}

func validateLocalPath(path string, wantDirectory bool, stat fileStat) (string, error) {
	if path == "" || strings.ContainsRune(path, 0) || strings.Contains(path, "%") {
		return "", fmt.Errorf("%w: path is empty or contains expansion syntax", ErrInvalidTemplate)
	}
	path = filepath.FromSlash(path)
	if strings.HasPrefix(path, `\\`) {
		return "", fmt.Errorf("%w: UNC and device paths are not allowed", ErrInvalidTemplate)
	}
	if !filepath.IsAbs(path) || filepath.VolumeName(path) == "" {
		return "", fmt.Errorf("%w: path must be an absolute local Windows path", ErrInvalidTemplate)
	}
	path = filepath.Clean(path)
	info, err := stat(path)
	if err != nil {
		return "", fmt.Errorf("%w: path is unavailable", ErrInvalidTemplate)
	}
	if wantDirectory != info.IsDir() {
		if wantDirectory {
			return "", fmt.Errorf("%w: workingDirectory is not a directory", ErrInvalidTemplate)
		}
		return "", fmt.Errorf("%w: executablePath is not a file", ErrInvalidTemplate)
	}
	if !wantDirectory && !info.Mode().IsRegular() {
		return "", fmt.Errorf("%w: executablePath is not a regular file", ErrInvalidTemplate)
	}
	return path, nil
}
