package config

import (
	"fmt"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"
)

// ExampleURLs 是 config.example.toml 的下载顺序。
var ExampleURLs = []string{
	"https://cdn.jsdelivr.net/gh/hangone/WeBan@main/config.example.toml",
	"https://fastly.jsdelivr.net/gh/hangone/WeBan@main/config.example.toml",
	"https://gh-proxy.com/https://raw.githubusercontent.com/hangone/WeBan/main/config.example.toml",
	"https://ghfast.top/https://raw.githubusercontent.com/hangone/WeBan/main/config.example.toml",
}

// File 保留 settings、ai、account 的 TOML 原始类型。account 是数组表。
type File struct {
	Settings map[string]any   `toml:"settings"`
	AI       map[string]any   `toml:"ai"`
	Account  []map[string]any `toml:"account"`
}

func Load(path string) (File, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return File{}, err
	}
	return ParseTOML(string(b))
}

func ParseTOML(text string) (File, error) {
	var f File
	if err := toml.Unmarshal([]byte(text), &f); err != nil {
		return File{}, err
	}
	if f.Settings == nil {
		f.Settings = map[string]any{}
	}
	if f.AI == nil {
		f.AI = map[string]any{}
	}
	if f.Account == nil {
		f.Account = []map[string]any{}
	}
	return f, nil
}

func ValidTOML(text string) error {
	var v any
	return toml.Unmarshal([]byte(text), &v)
}

// Get 账号级优先。空字符串回退到全局，全局缺键再用 def。
func Get(account, global map[string]any, key string, def any) any {
	if account != nil {
		if val, ok := account[key]; ok && val != nil && val != "" {
			return val
		}
	}
	if global != nil {
		if val, ok := global[key]; ok {
			return val
		}
	}
	return def
}

// MergeAI 按 CLI、环境变量、配置文件合并 [ai]。enable 接受 1/true/yes。
func MergeAI(ai map[string]any, cli CLI) map[string]any {
	merged := map[string]any{}
	for k, v := range ai {
		merged[k] = v
	}
	apply := func(key, envKey string, set bool, cliVal any, enable bool) {
		if set {
			if enable {
				merged[key] = Truthy(fmt.Sprint(cliVal))
				return
			}
			merged[key] = cliVal
			return
		}
		if v, ok := os.LookupEnv(envKey); ok {
			if enable {
				merged[key] = Truthy(v)
				return
			}
			merged[key] = v
		}
	}
	apply("enable", "WB_AI_ENABLE", cli.AIEnable != nil, deref(cli.AIEnable), true)
	apply("base_url", "WB_AI_BASE_URL", cli.AIBaseURL != nil, deref(cli.AIBaseURL), false)
	apply("api_key", "WB_AI_API_KEY", cli.AIAPIKey != nil, deref(cli.AIAPIKey), false)
	apply("model", "WB_AI_MODEL", cli.AIModel != nil, deref(cli.AIModel), false)
	apply("timeout", "WB_AI_TIMEOUT", cli.AITimeout != nil, derefInt(cli.AITimeout), false)
	apply("max_retries", "WB_AI_MAX_RETRIES", cli.AIMaxRetries != nil, derefInt(cli.AIMaxRetries), false)
	if v, ok := merged["enable"]; ok {
		merged["enable"] = AsBool(v)
	}
	return merged
}

func deref(p *string) any {
	if p == nil {
		return ""
	}
	return *p
}

func derefInt(p *int) any {
	if p == nil {
		return 0
	}
	return *p
}

// Truthy 忽略首尾空白和大小写，仅 1/true/yes 为真。
func Truthy(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "1", "true", "yes":
		return true
	default:
		return false
	}
}

// AsBool 字符串按 Truthy 判断，整数非零为真，浮点数非零且非 NaN 为真。
// 布尔值保持不变，nil 为假，其他类型为真。
func AsBool(v any) bool {
	switch t := v.(type) {
	case string:
		return Truthy(t)
	case bool:
		return t
	case int:
		return t != 0
	case int64:
		return t != 0
	case float64:
		return t != 0 && !math.IsNaN(t)
	case nil:
		return false
	default:
		return true
	}
}

// AsInt 截断浮点数，布尔值转成 0/1，字符串去除首尾空白后按十进制整数解析。
func AsInt(v any) (int, error) {
	switch t := v.(type) {
	case int:
		return t, nil
	case int64:
		if int64(int(t)) != t {
			return 0, numErr("int", fmt.Sprint(t))
		}
		return int(t), nil
	case float64:
		if math.IsNaN(t) || math.IsInf(t, 0) || t > math.MaxInt || t < math.MinInt {
			return 0, numErr("int", fmt.Sprint(t))
		}
		return int(t), nil
	case bool:
		if t {
			return 1, nil
		}
		return 0, nil
	case string:
		n, err := strconv.Atoi(strings.TrimSpace(t))
		if err != nil {
			return 0, err
		}
		return n, nil
	default:
		return 0, numErr("int", fmt.Sprint(v))
	}
}

// AsFloat 接受整数、浮点数、布尔值和浮点数字符串。
// 布尔值转成 0/1，字符串忽略首尾空白。
func AsFloat(v any) (float64, error) {
	switch t := v.(type) {
	case float64:
		return t, nil
	case int:
		return float64(t), nil
	case int64:
		return float64(t), nil
	case bool:
		if t {
			return 1, nil
		}
		return 0, nil
	case string:
		return strconv.ParseFloat(strings.TrimSpace(t), 64)
	default:
		return 0, numErr("float", fmt.Sprint(v))
	}
}

// AsText 把配置值变成交给客户端的字符串。
func AsText(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case nil:
		return ""
	case int:
		return strconv.Itoa(t)
	case int64:
		return strconv.FormatInt(t, 10)
	case float64:
		if !math.IsInf(t, 0) && !math.IsNaN(t) && t == math.Trunc(t) && t <= math.MaxInt64 && t >= math.MinInt64 {
			return strconv.FormatInt(int64(t), 10)
		}
		return strconv.FormatFloat(t, 'f', -1, 64)
	case bool:
		if t {
			return "True"
		}
		return "False"
	default:
		return fmt.Sprint(t)
	}
}

func Falsy(v any) bool {
	switch t := v.(type) {
	case nil:
		return true
	case string:
		return t == ""
	case bool:
		return !t
	case int:
		return t == 0
	case int64:
		return t == 0
	case float64:
		return t == 0 || math.IsNaN(t)
	default:
		return false
	}
}

func numErr(fn, num string) error {
	return &strconv.NumError{Func: fn, Num: num, Err: strconv.ErrSyntax}
}

// Valid 要求 tenant_name 非空，且 username 非空，或 user_id 与 token 都非空。
func Valid(account map[string]any) bool {
	if account == nil {
		return false
	}
	tenant := Stripped(account, "tenant_name")
	user := Stripped(account, "username")
	id := Stripped(account, "user_id")
	token := Stripped(account, "token")
	return tenant != "" && (user != "" || (id != "" && token != ""))
}

func Stripped(account map[string]any, key string) string {
	v, ok := account[key]
	if !ok || v == nil {
		return ""
	}
	s, ok := v.(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(s)
}

func Escape(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	return strings.ReplaceAll(s, `"`, `\"`)
}

func AccountSnippet(tenant, user, pass string) string {
	return "\n[[account]]\n" +
		`tenant_name = "` + Escape(tenant) + "\"\n" +
		`username = "` + Escape(user) + "\"\n" +
		`password = "` + Escape(pass) + "\"\n"
}

func FillTemplate(content, tenant, user, pass string) string {
	repl := map[string]string{
		"tenant_name": tenant,
		"username":    user,
		"password":    pass,
	}
	for _, key := range []string{"tenant_name", "username", "password"} {
		content = replaceFirst(content, key, repl[key])
	}
	return content
}

func replaceFirst(content, key, val string) string {
	re := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(key) + ` = ""$`)
	loc := re.FindStringIndex(content)
	if loc == nil {
		return content
	}
	return content[:loc[0]] + key + ` = "` + Escape(val) + `"` + content[loc[1]:]
}

const GeneratedHeader = "# WeBan 配置文件（由程序自动生成）\n[settings]\n"
