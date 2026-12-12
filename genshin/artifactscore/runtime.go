package artifactscore

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/dop251/goja"
)

// bridgeSource 只提供评分所需的纯 JavaScript 对象，不向规则开放文件、网络或系统接口。
//
//go:embed bridge.js
var bridgeSource string

// scoreRuntime 在同一版本的上游模块和元数据上执行评分，并串行保护 JavaScript 虚拟机。
type scoreRuntime struct {
	mu    sync.Mutex
	vm    *goja.Runtime
	score goja.Callable
}

// 模块转换只接受上游使用的静态导入和导出；未支持的语法会在编译时拒绝整份快照。
var (
	moduleImportPattern = regexp.MustCompile(`(?m)^[\t ]*import\s+([^;]+?)\s+from\s+['"]([^'"\r\n]+)['"][\t ]*;?`)
	sideImportPattern   = regexp.MustCompile(`(?m)^[\t ]*import\s+['"]([^'"\r\n]+)['"][\t ]*;?`)
	defaultExport       = regexp.MustCompile(`(?m)^([\t ]*)export\s+default\s+`)
	declarationExport   = regexp.MustCompile(`(?m)^([\t ]*)export\s+(const|let|var|function|class)\s+([A-Za-z_$][A-Za-z0-9_$]*)`)
	namedExport         = regexp.MustCompile(`(?m)^[\t ]*export\s*\{([^}]+)\}[\t ]*;?`)
	moduleIdentifier    = regexp.MustCompile(`^[A-Za-z_$][A-Za-z0-9_$]*$`)
)

// newRuntime 先编译全部下载模块，再逐角色验证，确保不完整或不兼容的规则不会成为可用快照。
func newRuntime(files map[string]string) (*scoreRuntime, error) {
	for _, name := range []string{
		"models/artis/ArtisMark.js", "models/artis/ArtisMarkCfg.js",
		"resources/meta-gs/artifact/artis-mark.js", "resources/meta-gs/artifact/extra.js",
		"resources/meta-gs/artifact/alias.js", "resources/meta-gs/artifact/data.json",
	} {
		if strings.TrimSpace(files[name]) == "" {
			return nil, fmt.Errorf("评分规则缺少文件 %s", name)
		}
	}

	// 将角色 JSON 缩减为评分需要的字段，避免把天赋和伤害计算数据放进常驻虚拟机。
	characters := make([]map[string]any, 0)
	moduleNames := make([]string, 0)
	for name, source := range files {
		if path.Clean(name) != name || strings.Contains(name, `\`) || strings.HasPrefix(name, "/") {
			return nil, fmt.Errorf("评分规则路径非法 %q", name)
		}
		if strings.HasSuffix(name, ".js") {
			moduleNames = append(moduleNames, name)
			// 每条动态角色规则都必须具备同目录元数据，才能在激活前实际执行验证。
			if strings.HasPrefix(name, "resources/meta-gs/character/") && strings.HasSuffix(name, "/artis.js") {
				if _, exists := files[strings.TrimSuffix(name, "artis.js")+"data.json"]; !exists {
					return nil, fmt.Errorf("角色评分规则 %s 缺少对应元数据", name)
				}
			}
		}
		if strings.HasPrefix(name, "resources/meta-gs/character/") && strings.HasSuffix(name, "/data.json") && len(strings.Split(name, "/")) >= 5 {
			var raw map[string]any
			if err := json.Unmarshal([]byte(source), &raw); err != nil {
				return nil, fmt.Errorf("角色评分数据 %s 无效: %w", name, err)
			}
			data := map[string]any{}
			for _, key := range []string{"id", "name", "abbr", "elem", "baseAttr"} {
				if value, ok := raw[key]; ok {
					data[key] = value
				}
			}
			if data["name"] == nil || data["baseAttr"] == nil {
				return nil, fmt.Errorf("角色评分数据 %s 缺少名称或基础属性", name)
			}
			characters = append(characters, map[string]any{"path": name, "data": data})
		}
	}
	if len(characters) == 0 {
		return nil, errors.New("评分规则缺少角色元数据")
	}
	var sets map[string]any
	if err := json.Unmarshal([]byte(files["resources/meta-gs/artifact/data.json"]), &sets); err != nil {
		return nil, fmt.Errorf("圣遗物套装数据无效: %w", err)
	}
	sort.Strings(moduleNames)
	sort.Slice(characters, func(i, j int) bool { return characters[i]["path"].(string) < characters[j]["path"].(string) })

	// 每个模块先独立编译，只有全部通过才执行；模块工厂不持有任何 Go 宿主对象。
	programs := make([]*goja.Program, 0, len(moduleNames))
	for _, name := range moduleNames {
		translated, err := translateModule(name, files[name], files)
		if err != nil {
			return nil, err
		}
		quoted, _ := json.Marshal(name)
		source := "__abgiRegister(" + string(quoted) + ", function(exports, __import, __default) {\n\"use strict\";\n" + translated + "\n});"
		program, err := goja.Compile(name, source, true)
		if err != nil {
			return nil, fmt.Errorf("评分模块 %s 编译失败: %w", name, err)
		}
		programs = append(programs, program)
	}
	runtime := &scoreRuntime{vm: goja.New()}
	if err := runtime.runLimited(2*time.Second, func() error {
		if _, err := runtime.vm.RunScript("abgi-artifact-bridge.js", bridgeSource); err != nil {
			return err
		}
		for _, program := range programs {
			if _, err := runtime.vm.RunProgram(program); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return nil, fmt.Errorf("初始化评分模块失败: %w", err)
	}

	// 元数据只以 JSON 字符串进入虚拟机，规则无法通过 Go 反射获得宿主能力。
	payload, err := json.Marshal(map[string]any{"characters": characters, "artifactSets": sets, "modules": moduleNames})
	if err != nil {
		return nil, err
	}
	initialize, ok := goja.AssertFunction(runtime.vm.Get("__abgiInit"))
	if !ok {
		return nil, errors.New("评分桥接初始化函数不存在")
	}
	if err := runtime.runLimited(time.Second, func() error {
		_, err := initialize(goja.Undefined(), runtime.vm.ToValue(string(payload)))
		return err
	}); err != nil {
		return nil, fmt.Errorf("加载评分元数据失败: %w", err)
	}
	runtime.score, ok = goja.AssertFunction(runtime.vm.Get("__abgiScore"))
	if !ok {
		return nil, errors.New("评分桥接函数不存在")
	}
	validate, ok := goja.AssertFunction(runtime.vm.Get("__abgiValidate"))
	if !ok {
		return nil, errors.New("评分规则校验函数不存在")
	}
	for _, character := range characters {
		name := character["path"].(string)
		if err := runtime.runLimited(time.Second, func() error {
			_, err := validate(goja.Undefined(), runtime.vm.ToValue(name))
			return err
		}); err != nil {
			return nil, fmt.Errorf("角色规则 %s 校验失败: %w", name, err)
		}
	}
	return runtime, nil
}

// Score 接收现有角色面板的 JSON 等价对象，返回与旧接口兼容的评分明细数组。
func (r *scoreRuntime) Score(input map[string]any) ([]byte, error) {
	payload, err := json.Marshal(input)
	if err != nil {
		return nil, fmt.Errorf("角色评分输入无效: %w", err)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	var result []byte
	err = r.runLimited(time.Second, func() error {
		value, err := r.score(goja.Undefined(), r.vm.ToValue(string(payload)))
		if err != nil {
			return err
		}
		result = []byte(value.String())
		if !json.Valid(result) {
			return errors.New("上游评分返回了无效 JSON")
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("执行喵喵评分失败: %w", err)
	}
	return result, nil
}

// runLimited 在持有虚拟机独占权时执行；超时回调结束后才清除中断，防止污染下次请求。
func (r *scoreRuntime) runLimited(limit time.Duration, action func() error) error {
	finished := make(chan struct{})
	timer := time.AfterFunc(limit, func() {
		r.vm.Interrupt(errors.New("评分规则执行超时"))
		close(finished)
	})
	defer func() {
		if !timer.Stop() {
			<-finished
		}
		r.vm.ClearInterrupt()
	}()
	return action()
}

// translateModule 保留上游函数和条件规则，只把受限的静态 ESM 声明适配为模块工厂。
func translateModule(name, source string, files map[string]string) (string, error) {
	var conversionErr error
	resolve := func(specifier string) string {
		if specifier == "lodash" || specifier == "#miao" || specifier == "#miao.models" {
			return specifier
		}
		if !strings.HasPrefix(specifier, "./") && !strings.HasPrefix(specifier, "../") {
			conversionErr = fmt.Errorf("评分模块 %s 不允许导入 %q", name, specifier)
			return ""
		}
		target := path.Clean(path.Join(path.Dir(name), specifier))
		if _, exists := files[target]; !exists || !strings.HasSuffix(target, ".js") {
			conversionErr = fmt.Errorf("评分模块 %s 缺少依赖 %s", name, target)
		}
		return target
	}
	quote := func(value string) string { data, _ := json.Marshal(value); return string(data) }
	source = moduleImportPattern.ReplaceAllStringFunc(source, func(statement string) string {
		match := moduleImportPattern.FindStringSubmatch(statement)
		binding, target := strings.TrimSpace(match[1]), resolve(match[2])
		if strings.HasPrefix(binding, "{") && strings.HasSuffix(binding, "}") {
			pairs, err := moduleBindings(strings.TrimSpace(binding[1:len(binding)-1]), ":")
			if err != nil {
				conversionErr = fmt.Errorf("评分模块 %s 导入无效: %w", name, err)
			}
			return "const {" + strings.Join(pairs, ",") + "} = __import(" + quote(target) + ");"
		}
		if strings.HasPrefix(binding, "* as ") && moduleIdentifier.MatchString(strings.TrimSpace(binding[5:])) {
			return "const " + strings.TrimSpace(binding[5:]) + " = __import(" + quote(target) + ");"
		}
		if !moduleIdentifier.MatchString(binding) {
			conversionErr = fmt.Errorf("评分模块 %s 包含不支持的导入声明 %q", name, binding)
		}
		// 默认导入使用惰性代理，保留 ArtisMark 与 ArtisMarkCfg 的循环引用。
		return "const " + binding + " = __default(" + quote(target) + ");"
	})
	source = sideImportPattern.ReplaceAllStringFunc(source, func(statement string) string {
		match := sideImportPattern.FindStringSubmatch(statement)
		return "__import(" + quote(resolve(match[1])) + ");"
	})
	source = defaultExport.ReplaceAllString(source, "${1}exports.default = ")
	var exportTail []string
	source = declarationExport.ReplaceAllStringFunc(source, func(statement string) string {
		match := declarationExport.FindStringSubmatch(statement)
		exportTail = append(exportTail, "Object.defineProperty(exports,"+quote(match[3])+",{enumerable:true,get:()=>"+match[3]+"});")
		return match[1] + match[2] + " " + match[3]
	})
	source = namedExport.ReplaceAllStringFunc(source, func(statement string) string {
		match := namedExport.FindStringSubmatch(statement)
		pairs, err := moduleBindings(match[1], ":")
		if err != nil {
			conversionErr = fmt.Errorf("评分模块 %s 导出无效: %w", name, err)
		}
		for _, pair := range pairs {
			parts := strings.Split(pair, ":")
			local, exported := parts[0], parts[0]
			if len(parts) == 2 {
				exported = parts[1]
			}
			exportTail = append(exportTail, "Object.defineProperty(exports,"+quote(exported)+",{enumerable:true,get:()=>"+local+"});")
		}
		return ""
	})
	if conversionErr != nil {
		return "", conversionErr
	}
	return source + "\n" + strings.Join(exportTail, "\n"), nil
}

// moduleBindings 只接受标识符及 as 别名，避免导入声明夹带可执行表达式。
func moduleBindings(list, separator string) ([]string, error) {
	var result []string
	for _, entry := range strings.Split(list, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		parts := strings.Fields(entry)
		if len(parts) == 1 && moduleIdentifier.MatchString(parts[0]) {
			result = append(result, parts[0])
		} else if len(parts) == 3 && parts[1] == "as" && moduleIdentifier.MatchString(parts[0]) && moduleIdentifier.MatchString(parts[2]) {
			result = append(result, parts[0]+separator+parts[2])
		} else {
			return nil, fmt.Errorf("不支持的绑定 %q", entry)
		}
	}
	return result, nil
}
