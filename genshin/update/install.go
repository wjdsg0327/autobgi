package genshinupdate

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func readINI(data []byte) map[string]string {
	out := map[string]string{}
	section := ""
	scanner := bufio.NewScanner(strings.NewReader(strings.TrimPrefix(string(data), "\ufeff")))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.ToLower(line[1 : len(line)-1])
			continue
		}
		if section != "general" || strings.HasPrefix(line, ";") || strings.HasPrefix(line, "#") {
			continue
		}
		if k, v, ok := strings.Cut(line, "="); ok {
			out[strings.ToLower(strings.TrimSpace(k))] = strings.TrimSpace(v)
		}
	}
	return out
}

func detect(opts Options) (Installation, error) {
	var out Installation
	dir := opts.GameDir
	if opts.GameExe != "" {
		exePath := opts.GameExe
		if !filepath.IsAbs(exePath) && dir != "" {
			exePath = filepath.Join(dir, exePath)
		}
		dir = filepath.Dir(exePath)
	}
	if dir == "" {
		return out, errors.New("必须指定原神 GameDir 或 GameExe")
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return out, err
	}
	st, err := os.Lstat(dir)
	if err != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return out, fmt.Errorf("游戏目录无效: %s", dir)
	}
	data, err := os.ReadFile(filepath.Join(dir, "config.ini"))
	if err != nil {
		return out, fmt.Errorf("读取游戏 config.ini: %w", err)
	}
	ini := readINI(data)
	region := opts.Region
	if region == "" {
		switch ini["channel"] {
		case "14":
			region = RegionBilibili
		default:
			region = RegionCN
		}
		if ini["cps"] == "hyp_hoyoverse" || ini["game_biz"] == "hk4e_global" {
			region = RegionGlobal
		}
		if _, err := os.Stat(filepath.Join(dir, "GenshinImpact.exe")); err == nil {
			region = RegionGlobal
		}
	}
	if region != RegionCN && region != RegionGlobal && region != RegionBilibili {
		return out, fmt.Errorf("不支持的原神区服: %q", region)
	}
	exe := "YuanShen.exe"
	dataDir := "YuanShen_Data"
	if region == RegionGlobal {
		exe = "GenshinImpact.exe"
		dataDir = "GenshinImpact_Data"
	}
	if opts.GameExe != "" && !strings.EqualFold(filepath.Base(opts.GameExe), exe) {
		return out, errors.New("GameExe 与区服不一致")
	}
	st, err = os.Lstat(filepath.Join(dir, exe))
	if err != nil || !st.Mode().IsRegular() {
		return out, fmt.Errorf("游戏可执行文件不存在或不是普通文件: %s", exe)
	}
	version := ini["game_version"]
	if !validVersion(version) {
		return out, fmt.Errorf("config.ini game_version 无效: %q", version)
	}
	voices := opts.VoiceLanguages
	if voices == nil {
		// The persistent list is authoritative; directory detection covers older installs.
		list, _ := os.ReadFile(filepath.Join(dir, dataDir, "Persistent", "audio_lang_14"))
		names := map[string]string{"Chinese": "zh-cn", "English(US)": "en-us", "Japanese": "ja-jp", "Korean": "ko-kr"}
		for _, lang := range []string{"Chinese", "English(US)", "Japanese", "Korean"} {
			present := strings.Contains(string(list), lang)
			packageLang := lang
			if lang == "English(US)" {
				packageLang = "English"
			}
			if st, e := os.Stat(filepath.Join(dir, "Audio_"+packageLang+"_pkg_version")); e == nil && st.Mode().IsRegular() {
				present = true
			}
			for _, base := range []string{"StreamingAssets", "Persistent"} {
				st, e := os.Stat(filepath.Join(dir, dataDir, base, "AudioAssets", lang))
				if e == nil && st.IsDir() {
					present = true
				}
			}
			if present {
				voices = append(voices, names[lang])
			}
		}
	}
	seen := map[string]bool{}
	var clean []string
	for _, lang := range voices {
		if lang != "zh-cn" && lang != "en-us" && lang != "ja-jp" && lang != "ko-kr" {
			return out, fmt.Errorf("不支持的语音包: %s", lang)
		}
		if !seen[lang] {
			clean = append(clean, lang)
			seen[lang] = true
		}
	}
	return Installation{RecoveryRequired: RecoveryRequired(opts), GameDir: dir, GameExe: filepath.Join(dir, exe), Region: region, CurrentVersion: version, VoiceLanguages: clean}, nil
}

func validVersion(s string) bool {
	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return false
	}
	for _, p := range parts {
		if p == "" {
			return false
		}
		for _, c := range p {
			if c < '0' || c > '9' {
				return false
			}
		}
	}
	return true
}

// safePath rejects traversal, Windows drive/ADS names, reserved device names and
// every existing symlink ancestor, including junctions reported by os.Lstat.
func safePath(root, name string) (string, error) {
	name = strings.ReplaceAll(name, "\\", "/")
	if name == "" || strings.HasPrefix(name, "/") || strings.ContainsAny(name, ":\x00") {
		return "", fmt.Errorf("不安全清单路径 %q", name)
	}
	parts := strings.Split(name, "/")
	for _, p := range parts {
		if p == "" || p == "." || p == ".." || strings.TrimRight(p, ". ") != p {
			return "", fmt.Errorf("不安全清单路径 %q", name)
		}
		stem := strings.ToUpper(strings.SplitN(p, ".", 2)[0])
		if stem == "CON" || stem == "PRN" || stem == "AUX" || stem == "NUL" || (len(stem) == 4 && (strings.HasPrefix(stem, "COM") || strings.HasPrefix(stem, "LPT")) && stem[3] >= '0' && stem[3] <= '9') {
			return "", fmt.Errorf("保留路径 %q", name)
		}
	}
	full := root
	for _, p := range parts {
		full = filepath.Join(full, p)
		st, err := os.Lstat(full)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return "", err
		}
		if st.Mode()&os.ModeSymlink != 0 || st.Mode()&os.ModeIrregular != 0 {
			return "", fmt.Errorf("拒绝链接路径 %s", full)
		}
	}
	return full, nil
}
