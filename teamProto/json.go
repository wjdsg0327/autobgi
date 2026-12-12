package teamProto

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"
	"unicode/utf8"
)

// decodeStrict 拒绝未知字段、重复键和尾随内容，避免两端对同一报文产生不同解释。
func decodeStrict(data []byte, dst any) error {
	if !utf8.Valid(data) || !json.Valid(data) {
		return errors.New("无效的 JSON 报文")
	}
	if err := rejectDuplicateKeys(json.NewDecoder(bytes.NewReader(data))); err != nil {
		return err
	}
	if err := rejectNoncanonicalFields(data, reflect.TypeOf(dst)); err != nil {
		return err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		return fmt.Errorf("JSON 字段无效: %w", err)
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return errors.New("JSON 报文存在尾随内容")
	}
	return nil
}

// rejectNoncanonicalFields 补足标准库大小写不敏感的行为，确保字段名只能按约定拼写。
func rejectNoncanonicalFields(data []byte, valueType reflect.Type) error {
	for valueType.Kind() == reflect.Pointer {
		valueType = valueType.Elem()
	}
	if valueType.Kind() != reflect.Struct {
		return nil
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	allowed := make(map[string]bool)
	for i := 0; i < valueType.NumField(); i++ {
		field := valueType.Field(i)
		name := strings.Split(field.Tag.Get("json"), ",")[0]
		if field.IsExported() && name != "" && name != "-" {
			allowed[name] = true
		}
	}
	for name := range fields {
		if !allowed[name] {
			return fmt.Errorf("未知或大小写错误的 JSON 字段 %q", name)
		}
	}
	return nil
}

// rejectDuplicateKeys 对嵌套对象同样检查，防止鉴权字段被后出现的同名键覆盖。
func rejectDuplicateKeys(decoder *json.Decoder) error {
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	delimiter, ok := token.(json.Delim)
	if !ok {
		return nil
	}
	if delimiter == '{' {
		return checkObjectKeys(decoder)
	}
	for decoder.More() {
		if err := rejectDuplicateKeys(decoder); err != nil {
			return err
		}
	}
	_, err = decoder.Token()
	return err
}

// checkObjectKeys 按对象维护键集合，使不同对象可以合法使用同名字段。
func checkObjectKeys(decoder *json.Decoder) error {
	keys := make(map[string]bool)
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return err
		}
		key := token.(string)
		if keys[key] {
			return fmt.Errorf("JSON 存在重复字段 %q", key)
		}
		keys[key] = true
		if err := rejectDuplicateKeys(decoder); err != nil {
			return err
		}
	}
	_, err := decoder.Token()
	return err
}

// requireFields 区分合法零值与字段缺失，尤其保留坐标零点和按键抬起的语义。
func requireFields(data []byte, names ...string) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil || fields == nil {
		return errors.New("JSON 报文必须是对象")
	}
	for _, name := range names {
		value, exists := fields[name]
		if !exists || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return fmt.Errorf("缺少必填字段 %q", name)
		}
	}
	return nil
}
