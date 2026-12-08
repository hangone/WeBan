package jsonx

import (
	"strconv"
	"strings"
)

func Map(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

func Slice(v any) []any {
	s, _ := v.([]any)
	return s
}

func String(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case nil:
		return ""
	case float64:
		if t == float64(int64(t)) {
			return strconv.FormatInt(int64(t), 10)
		}
		return strconv.FormatFloat(t, 'f', -1, 64)
	case bool:
		if t {
			return "true"
		}
		return "false"
	default:
		return strings.TrimSpace(toString(v))
	}
}

func toString(v any) string {
	switch t := v.(type) {
	case int:
		return strconv.Itoa(t)
	case int64:
		return strconv.FormatInt(t, 10)
	case jsonNumber:
		return string(t)
	default:
		return ""
	}
}

type jsonNumber string

func Int(v any) int {
	switch t := v.(type) {
	case int:
		return t
	case int64:
		return int(t)
	case float64:
		return int(t)
	case string:
		n, _ := strconv.Atoi(strings.TrimSpace(t))
		return n
	case bool:
		if t {
			return 1
		}
		return 0
	default:
		return 0
	}
}

func Float(v any) float64 {
	switch t := v.(type) {
	case float64:
		return t
	case int:
		return float64(t)
	case int64:
		return float64(t)
	case string:
		n, _ := strconv.ParseFloat(strings.TrimSpace(t), 64)
		return n
	default:
		return 0
	}
}

func Bool(v any) bool {
	switch t := v.(type) {
	case bool:
		return t
	case string:
		s := strings.ToLower(strings.TrimSpace(t))
		return s == "1" || s == "true" || s == "yes" || s == "on"
	case float64:
		return t != 0
	case int:
		return t != 0
	default:
		return false
	}
}

// CodeOK 对齐官方 checkCode。code 缺失或 JSON null 按 0。空对象视为失败。
func CodeOK(data map[string]any, allow200 bool) bool {
	if len(data) == 0 {
		return false
	}
	code, ok := data["code"]
	num := 0
	if ok && code != nil {
		switch t := code.(type) {
		case float64:
			num = int(t)
		case int:
			num = t
		case int64:
			num = int(t)
		case string:
			n, err := strconv.Atoi(strings.TrimSpace(t))
			if err != nil {
				f, ferr := strconv.ParseFloat(strings.TrimSpace(t), 64)
				if ferr != nil {
					return false
				}
				num = int(f)
			} else {
				num = n
			}
		case bool:
			if t {
				num = 1
			}
		default:
			return false
		}
	}
	if allow200 {
		return num == 0 || num == 1 || num == 200
	}
	return num == 0 || num == 1
}
