package api

import (
	"crypto/aes"
	"crypto/cipher"
	crand "crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

type kv struct {
	k string
	v any
}

// timestamp 取 UnixNano 十进制，按 intLen/fracLen 切片。fracLen 为 0 时不带小数点。
func timestamp(intLen, fracLen int) string {
	t := strconv.FormatInt(time.Now().UnixNano(), 10)
	head := cut(t, 0, intLen)
	if fracLen == 0 {
		return head
	}
	frac := strings.TrimRight(cut(t, intLen, intLen+fracLen), "0")
	if frac == "" {
		return head
	}
	return head + "." + frac
}

func cut(s string, i, j int) string {
	if i < 0 {
		i = 0
	}
	if j < i {
		j = i
	}
	if i > len(s) {
		return ""
	}
	if j > len(s) {
		j = len(s)
	}
	return s[i:j]
}

func pkcs7Pad(data []byte, blockSize int) []byte {
	n := blockSize - (len(data) % blockSize)
	out := make([]byte, len(data)+n)
	copy(out, data)
	for i := len(data); i < len(out); i++ {
		out[i] = byte(n)
	}
	return out
}

// encryptLogin AES-ECB PKCS7。密钥是 urlsafe-base64 d2JzNTEyAAAAAAAAAAAAAA==，输出 urlsafe base64。
func encryptLogin(plain []byte) string {
	key, err := base64.URLEncoding.DecodeString("d2JzNTEyAAAAAAAAAAAAAA==")
	if err != nil {
		panic(err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		panic(err)
	}
	padded := pkcs7Pad(plain, aes.BlockSize)
	dst := make([]byte, len(padded))
	for i := 0; i < len(padded); i += aes.BlockSize {
		block.Encrypt(dst[i:i+aes.BlockSize], padded[i:i+aes.BlockSize])
	}
	return base64.URLEncoding.EncodeToString(dst)
}

// encryptApinext AES-256-CBC。key 为 KkGv9d8E5jYb2xHwL3ZqRpXoNt6MmSge，iv 为 key 前 16 字节，密文做两次标准 base64。
func encryptApinext(plain []byte) string {
	key := []byte("KkGv9d8E5jYb2xHwL3ZqRpXoNt6MmSge")
	block, err := aes.NewCipher(key)
	if err != nil {
		panic(err)
	}
	padded := pkcs7Pad(plain, aes.BlockSize)
	dst := make([]byte, len(padded))
	cipher.NewCBCEncrypter(block, key[:aes.BlockSize]).CryptBlocks(dst, padded)
	once := base64.StdEncoding.EncodeToString(dst)
	return base64.StdEncoding.EncodeToString([]byte(once))
}

func signSHA1(secret string, fields []kv) string {
	m := make(map[string]string, len(fields))
	for _, f := range fields {
		if !signIncluded(f.v) {
			continue
		}
		m[f.k] = jsScalar(f.v)
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteString(secret)
	for _, k := range keys {
		b.WriteString(k)
		b.WriteString(m[k])
	}
	b.WriteString(secret)
	sum := sha1.Sum(utf16to8(b.String()))
	return strings.ToUpper(hex.EncodeToString(sum[:]))
}

// signIncluded 对齐官方 createSign 的 params[key] || params[key] === 0 过滤规则。
func signIncluded(v any) bool {
	switch t := v.(type) {
	case nil:
		return false
	case bool:
		return t
	case string:
		return t != ""
	case float64:
		return !math.IsNaN(t)
	case int, int64:
		return true
	default:
		return true
	}
}

// jsScalar 按 JavaScript 字符串化规则输出签名字段值。
func jsScalar(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case bool:
		if t {
			return "true"
		}
		return "false"
	case int:
		return strconv.Itoa(t)
	case int64:
		return strconv.FormatInt(t, 10)
	case float64:
		if math.IsNaN(t) {
			return "NaN"
		}
		if math.IsInf(t, 1) {
			return "Infinity"
		}
		if math.IsInf(t, -1) {
			return "-Infinity"
		}
		if t == math.Trunc(t) && t <= float64(math.MaxInt64) && t >= float64(math.MinInt64) {
			return strconv.FormatInt(int64(t), 10)
		}
		return strconv.FormatFloat(t, 'f', -1, 64)
	default:
		return formScalar(v)
	}
}

// utf16to8 复刻官方脚本的 UTF-16 编码转换行为。
func utf16to8(s string) []byte {
	out := make([]byte, 0, len(s))
	appendUnit := func(c uint16) {
		switch {
		case c >= 0x0001 && c <= 0x007f:
			out = append(out, byte(c))
		case c > 0x07ff:
			out = append(out, byte(0xe0|((c>>12)&0x0f)), byte(0x80|((c>>6)&0x3f)), byte(0x80|(c&0x3f)))
		default:
			out = append(out, byte(0xc0|((c>>6)&0x1f)), byte(0x80|(c&0x3f)))
		}
	}
	for _, r := range s {
		if r <= 0xffff {
			appendUnit(uint16(r))
			continue
		}
		r -= 0x10000
		appendUnit(uint16(0xd800 + ((r >> 10) & 0x3ff)))
		appendUnit(uint16(0xdc00 + (r & 0x3ff)))
	}
	return out
}

func newUUID() string {
	var buf [16]byte
	if _, err := crand.Read(buf[:]); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 10)
	}
	buf[6] = (buf[6] & 0x0f) | 0x40
	buf[8] = (buf[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", buf[0:4], buf[4:6], buf[6:8], buf[8:10], buf[10:16])
}

func orderedJSON(fields []kv) string {
	var b strings.Builder
	b.WriteByte('{')
	for i, f := range fields {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(asciiJSONString(f.k))
		b.WriteByte(':')
		b.WriteString(jsonValue(f.v))
	}
	b.WriteByte('}')
	return b.String()
}

func jsonValue(v any) string {
	switch t := v.(type) {
	case nil:
		return "null"
	case string:
		return asciiJSONString(t)
	case bool:
		if t {
			return "true"
		}
		return "false"
	case int:
		return strconv.Itoa(t)
	case int64:
		return strconv.FormatInt(t, 10)
	case float64:
		if !math.IsInf(t, 0) && !math.IsNaN(t) && t == math.Trunc(t) && t <= float64(math.MaxInt64) && t >= float64(math.MinInt64) {
			return strconv.FormatInt(int64(t), 10)
		}
		return strconv.FormatFloat(t, 'f', -1, 64)
	default:
		return asciiJSONString(fmt.Sprint(t))
	}
}

func asciiJSONString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			switch {
			case r < 0x20:
				fmt.Fprintf(&b, `\u%04x`, r)
			case r > 0xFFFF:
				r -= 0x10000
				hi := 0xD800 + (r >> 10)
				lo := 0xDC00 + (r & 0x3FF)
				fmt.Fprintf(&b, `\u%04x\u%04x`, hi, lo)
			case r > 0x7F:
				fmt.Fprintf(&b, `\u%04x`, r)
			default:
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}

func formScalar(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case bool:
		if t {
			return "true"
		}
		return "false"
	case int:
		return strconv.Itoa(t)
	case int64:
		return strconv.FormatInt(t, 10)
	case float64:
		if math.IsNaN(t) {
			return "nan"
		}
		if math.IsInf(t, 1) {
			return "inf"
		}
		if math.IsInf(t, -1) {
			return "-inf"
		}
		if t == math.Trunc(t) && t <= float64(math.MaxInt64) && t >= float64(math.MinInt64) {
			return strconv.FormatInt(int64(t), 10)
		}
		return strconv.FormatFloat(t, 'f', -1, 64)
	case nil:
		return "None"
	default:
		return fmt.Sprint(t)
	}
}

func isTruthy(v any) bool {
	switch t := v.(type) {
	case nil:
		return false
	case string:
		return t != ""
	case bool:
		return t
	case int:
		return t != 0
	case int64:
		return t != 0
	case float64:
		return t != 0 && !math.IsNaN(t)
	case []any:
		return len(t) != 0
	case map[string]any:
		return len(t) != 0
	default:
		return true
	}
}

func encodeForm(fields []kv) string {
	var b strings.Builder
	for i, f := range fields {
		if i > 0 {
			b.WriteByte('&')
		}
		b.WriteString(quotePlus(f.k))
		b.WriteByte('=')
		b.WriteString(quotePlus(formScalar(f.v)))
	}
	return b.String()
}

func quotePlus(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' || c == '_' || c == '.' || c == '~':
			b.WriteByte(c)
		case c == ' ':
			b.WriteByte('+')
		default:
			const digits = "0123456789ABCDEF"
			b.WriteByte('%')
			b.WriteByte(digits[c>>4])
			b.WriteByte(digits[c&0x0F])
		}
	}
	return b.String()
}

func formatLogValue(v any) string {
	switch t := v.(type) {
	case nil:
		return "None"
	case string:
		return quoteLogString(t)
	case bool:
		if t {
			return "True"
		}
		return "False"
	case int:
		return strconv.Itoa(t)
	case int64:
		return strconv.FormatInt(t, 10)
	case float64:
		if !math.IsNaN(t) && !math.IsInf(t, 0) && t == math.Trunc(t) && t <= float64(math.MaxInt64) && t >= float64(math.MinInt64) {
			return strconv.FormatInt(int64(t), 10)
		}
		return strconv.FormatFloat(t, 'f', -1, 64)
	default:
		return quoteLogString(fmt.Sprint(t))
	}
}

func quoteLogString(s string) string {
	quote := byte('\'')
	if strings.Contains(s, "'") && !strings.Contains(s, "\"") {
		quote = '"'
	}
	var b strings.Builder
	b.WriteByte(quote)
	for _, r := range s {
		switch {
		case r == '\\':
			b.WriteString(`\\`)
		case r == rune(quote):
			b.WriteByte('\\')
			b.WriteRune(r)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&b, `\x%02x`, r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte(quote)
	return b.String()
}

func formatLogFields(fields []kv) string {
	var b strings.Builder
	b.WriteByte('{')
	for i, f := range fields {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(quoteLogString(f.k))
		b.WriteString(": ")
		b.WriteString(formatLogValue(f.v))
	}
	b.WriteByte('}')
	return b.String()
}

func hasKV(fields []kv, key string) bool {
	for _, f := range fields {
		if f.k == key {
			return true
		}
	}
	return false
}
