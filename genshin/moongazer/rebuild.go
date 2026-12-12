package moongazer

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// change 保存字段的增加、删除与修改，RawMessage 可区分字段缺失和显式 null。
type change struct {
	Path   []string        `json:"p"`
	Before json.RawMessage `json:"b"`
	After  json.RawMessage `json:"a"`
}

// rebuild 用同一只读事务取得基线和后续批次，逐项还原、校验最终快照的内容摘要。
func (s *Store) rebuild(ctx context.Context, batch int64) (json.RawMessage, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var session, at, baseAt int64
	var expected, compressed []byte
	err = tx.QueryRowContext(ctx, `SELECT b.session,b.at,b.content_hash,s.taken_at,s.raw
		FROM batches b JOIN snapshots s ON s.session=b.session AND s.raw IS NOT NULL AND s.taken_at<=b.at
		WHERE b.id=? AND b.content_hash IS NOT NULL ORDER BY s.taken_at DESC,s.id DESC LIMIT 1`, batch).Scan(&session, &at, &expected, &baseAt, &compressed)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	raw, err := inflateJSON(compressed)
	if err != nil {
		return nil, err
	}
	doc, err := decodeValue(raw)
	if err != nil {
		return nil, err
	}
	// 同一时刻的批次已经包含在基线中；客户端只重放时间更晚且序号未超过目标的批次。
	rows, err := tx.QueryContext(ctx, "SELECT changes FROM batches WHERE session=? AND at>? AND id<=? ORDER BY id", session, baseAt, batch)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var data []byte
		if err := rows.Scan(&data); err != nil {
			return nil, err
		}
		payload, err := inflateJSON(data)
		if err != nil {
			return nil, err
		}
		var changes []change
		if err := json.Unmarshal(payload, &changes); err != nil {
			return nil, err
		}
		for _, c := range changes {
			doc, err = c.apply(doc, true, 0)
			if err != nil {
				return nil, fmt.Errorf("无法重建望月快照：%w", err)
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	if object, ok := doc.(map[string]any); ok {
		object["timestamp"] = json.Number(strconv.FormatInt(at, 10))
	}
	hash := sha256.Sum256(canonical(nil, doc))
	if !bytes.Equal(hash[:], expected) {
		return nil, errors.New("望月变化还原后的内容与数据库校验值不符")
	}
	return json.Marshal(doc)
}

// decodeValue 保留超过 JavaScript 整数范围的数值，供原样输出和内容校验。
func decodeValue(raw json.RawMessage) (any, error) {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var result any
	err := d.Decode(&result)
	return result, err
}

// apply 遍历字段路径，返回新的当前节点，使数组增删导致的切片头变化也能回写父层。
func (c change) apply(current any, present bool, depth int) (any, error) {
	if depth == len(c.Path) {
		if present != (c.Before != nil) {
			return nil, errors.New("变化的原始字段存在性不符")
		}
		if present {
			old, err := decodeValue(c.Before)
			if err != nil || (!reflect.DeepEqual(current, old) && !bytes.Equal(canonical(nil, old), canonical(nil, current))) {
				return nil, errors.New("变化的原始字段值不符")
			}
		}
		if c.After == nil {
			if depth == 0 {
				return nil, errors.New("变化试图移除整个快照")
			}
			return nil, nil
		}
		return decodeValue(c.After)
	}
	// 只有最终节点可以是新增字段；中间路径必须存在。
	part := c.Path[depth]
	remove := depth+1 == len(c.Path) && c.After == nil
	switch node := current.(type) {
	case map[string]any:
		old, ok := node[part]
		value, err := c.apply(old, ok, depth+1)
		if err != nil {
			return nil, err
		}
		if remove {
			delete(node, part)
		} else {
			node[part] = value
		}
		return node, nil
	case []any:
		// 角色由 GOOD key 定位，武器和圣遗物按实例 GUID 定位。其他数组整组替换。
		if depth != 1 {
			break
		}
		var key string
		switch c.Path[0] {
		case "characters":
			key = "key"
		case "weapons", "artifacts":
			key = "gi_guid"
		default:
			return nil, errors.New("不支持该数组的逐项变更")
		}
		index := -1
		var old any
		for i, entry := range node {
			object, _ := entry.(map[string]any)
			if id, ok := object[key].(string); ok && id == part {
				if index >= 0 {
					return nil, errors.New("变化键匹配了多个物品")
				}
				index, old = i, entry
			}
		}
		value, err := c.apply(old, index >= 0, depth+1)
		if err != nil {
			return nil, err
		}
		switch {
		case remove && index >= 0:
			node[index] = node[len(node)-1]
			node = node[:len(node)-1]
		case !remove && index >= 0:
			node[index] = value
		case !remove:
			node = append(node, value)
		}
		return node, nil
	}
	return nil, errors.New("变化的字段路径无效")
}

// canonical 对象按键、数组按各项的规范字节排序，并保留末尾逗号，与望月的 SHA-256 输入一致。
func canonical(dst []byte, value any) []byte {
	switch v := value.(type) {
	case map[string]any:
		keys := make([]string, 0, len(v))
		for key := range v {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		dst = append(dst, '{')
		for _, key := range keys {
			dst = append(quoteJSON(dst, key), ':')
			dst = append(canonical(dst, v[key]), ',')
		}
		return append(dst, '}')
	case []any:
		parts := make([][]byte, len(v))
		for i, entry := range v {
			parts[i] = canonical(nil, entry)
		}
		slices.SortFunc(parts, bytes.Compare)
		dst = append(dst, '[')
		for _, part := range parts {
			dst = append(dst, part...)
			dst = append(dst, ',')
		}
		return append(dst, ']')
	case string:
		return quoteJSON(dst, v)
	case json.Number:
		return append(dst, canonicalNumber(v)...)
	case bool:
		return strconv.AppendBool(dst, v)
	default:
		return append(dst, "null"...)
	}
}

// quoteJSON 仅转义 JSON 要求的引号、反斜线和控制字符，保留 HTML 字符和 Unicode 行分隔符。
func quoteJSON(out []byte, text string) []byte {
	const hex = "0123456789abcdef"
	out = append(out, '"')
	for i := 0; i < len(text); i++ {
		switch c := text[i]; c {
		case '"', '\\':
			out = append(out, '\\', c)
		case '\b':
			out = append(out, '\\', 'b')
		case '\t':
			out = append(out, '\\', 't')
		case '\n':
			out = append(out, '\\', 'n')
		case '\f':
			out = append(out, '\\', 'f')
		case '\r':
			out = append(out, '\\', 'r')
		default:
			if c < 0x20 {
				out = append(out, '\\', 'u', '0', '0', hex[c>>4], hex[c&15])
			} else {
				out = append(out, c)
			}
		}
	}
	return append(out, '"')
}

// canonicalNumber 保留整数精度；浮点数按 serde_json 的小数、指数切换边界输出最短表示。
func canonicalNumber(v json.Number) string {
	n := v.String()
	if !strings.ContainsAny(n, ".eE") && n != "-0" {
		// serde_json 将超出 i64/u64 的整数字面值转为浮点数。
		if strings.HasPrefix(n, "-") {
			if _, err := strconv.ParseInt(n, 10, 64); err == nil {
				return n
			}
		} else if _, err := strconv.ParseUint(n, 10, 64); err == nil {
			return n
		}
	}
	f, err := v.Float64()
	if err != nil {
		return n
	}
	scientific := strconv.FormatFloat(f, 'e', -1, 64)
	mantissa, exponent, _ := strings.Cut(scientific, "e")
	e, _ := strconv.Atoi(exponent)
	if e > 15 {
		return mantissa + "e+" + strconv.Itoa(e)
	}
	if e < -5 {
		return mantissa + "e" + strconv.Itoa(e)
	}
	fixed := strconv.FormatFloat(f, 'f', -1, 64)
	if !strings.Contains(fixed, ".") {
		fixed += ".0"
	}
	return fixed
}
