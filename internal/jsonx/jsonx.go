package jsonx

import (
	"math"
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

// CodeOK 对齐官方 checkCode。要求 code 存在且为精确整数 0、1（allow200 时额外允许 200）。
func CodeOK(data map[string]any, allow200 bool) bool {
	if len(data) == 0 {
		return false
	}
	code, ok := data["code"]
	if !ok || code == nil {
		return false
	}
	var num int64
	switch t := code.(type) {
	case float64:
		if math.IsNaN(t) || math.IsInf(t, 0) || t != math.Trunc(t) {
			return false
		}
		num = int64(t)
	case int:
		num = int64(t)
	case int64:
		num = t
	case string:
		text := strings.TrimSpace(t)
		n, err := strconv.ParseInt(text, 10, 64)
		if err != nil {
			f, ferr := strconv.ParseFloat(text, 64)
			if ferr != nil || math.IsNaN(f) || math.IsInf(f, 0) || f != math.Trunc(f) {
				return false
			}
			num = int64(f)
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
	if allow200 {
		return num == 0 || num == 1 || num == 200
	}
	return num == 0 || num == 1
}
