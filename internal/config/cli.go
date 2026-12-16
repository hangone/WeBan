package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// StatusError 是参数解析结束进程时的退出码。0 为帮助。
type StatusError struct{ Code int }

func (e *StatusError) Error() string { return fmt.Sprintf("exit %d", e.Code) }

// CLI 是命令行参数。指针为 nil 表示未出现在命令行。
type CLI struct {
	Config              *string
	DataDir             *string
	NonInteractive      bool
	StudyMode           *string
	ExamMode            *string
	RandomAnswer        *string
	CDPHost             *string
	CDPPort             *int
	MaxWorkers          *int
	TenantName          *string
	Username            *string
	Password            *string
	StudyTime           *string
	VideoSpeed          *float64
	ExamQuestionTime    *string
	ExamSubmitMatchRate *int
	BrowserPath         *string
	CaptchaURL          *string
	CaptchaToken        *string
	JupiterFallback     *string
	UserID              *string
	Token               *string
	Debug               bool
	AIEnable            *string
	AIBaseURL           *string
	AIAPIKey            *string
	AIModel             *string
	AITimeout           *int
	AIMaxRetries        *int
}

const usageText = `usage: WeBan [-h] [--config PATH] [--data-dir PATH] [--non-interactive]
             [--study-mode {false,true,force}]
             [--exam-mode {false,true,perfect,force}]
             [--random-answer {true,false}] [--cdp-host HOST]
             [--cdp-port PORT] [--max-workers N] [--tenant-name NAME]
             [--username USER] [--password PASS] [--study-time SEC]
             [--video-speed N] [--exam-question-time SEC]
             [--exam-submit-match-rate N] [--browser-path PATH]
             [--jupiter-fallback {true,false}] [--user-id ID] [--token TOKEN]
             [--debug] [--ai-enable {true,false}] [--ai-base-url URL]
             [--ai-api-key KEY] [--ai-model NAME] [--ai-timeout SEC]
             [--ai-max-retries N] [--captcha-url URL] [--captcha-token TOKEN]
`

const helpText = `usage: WeBan [-h] [--config PATH] [--data-dir PATH] [--non-interactive]
             [--study-mode {false,true,force}]
             [--exam-mode {false,true,perfect,force}]
             [--random-answer {true,false}] [--cdp-host HOST]
             [--cdp-port PORT] [--max-workers N] [--tenant-name NAME]
             [--username USER] [--password PASS] [--study-time SEC]
             [--video-speed N] [--exam-question-time SEC]
             [--exam-submit-match-rate N] [--browser-path PATH]
             [--jupiter-fallback {true,false}] [--user-id ID] [--token TOKEN]
             [--debug] [--ai-enable {true,false}] [--ai-base-url URL]
             [--ai-api-key KEY] [--ai-model NAME] [--ai-timeout SEC]
             [--ai-max-retries N] [--captcha-url URL] [--captcha-token TOKEN]

WeBan 学习自动化（多账号，可按项目交替学习+考试）

options:
  -h, --help            show this help message and exit
  --config PATH         配置文件路径（默认: 程序目录/config.toml）
  --data-dir PATH       数据目录：config.toml、logs、answer 都放在此目录下 （适合 Docker
                        挂载持久化，如 docker run -v ./data:/app/data -e
                        WB_DATA_DIR=/app/data）
  --non-interactive     无交互模式：所有输入使用默认值，不打开编辑器，末尾不等待回车
  --study-mode {false,true,force}
                        学习模式（覆盖配置文件）
  --exam-mode {false,true,perfect,force}
                        考试模式（覆盖配置文件）
  --random-answer {true,false}
                        题库外题目是否随机作答（覆盖配置文件）
  --cdp-host HOST       CDP 浏览器地址（覆盖配置文件）
  --cdp-port PORT       CDP 浏览器端口（覆盖配置文件）
  --max-workers N       多账号最大并发数（覆盖配置文件）
  --tenant-name NAME    单账号学校全称（与配置文件 tenant_name 对应；配合 --username
                        免配置文件，可配合环境变量 WB_TENANT_NAME）
  --username USER       单账号用户名（配合 --tenant-name，免配置文件，可配合环境变量 WB_USERNAME）
  --password PASS       单账号密码（默认同用户名，可配合环境变量 WB_PASSWORD）
  --study-time SEC      每门课学习时长 "基础,随机上限"（秒），如 "20,5"（覆盖配置文件）
  --video-speed N       视频课程倍速：0=不按视频时长等待，1=按原时长，2=2 倍速（覆盖配置文件）
  --exam-question-time SEC
                        每道考试题答题等待时长 "基础,随机上限"（秒），如 "3,3"（覆盖配置文件）
  --exam-submit-match-rate N
                        允许交卷的最低题库匹配率（百分比，覆盖配置文件）
  --browser-path PATH   浏览器可执行文件路径（覆盖配置文件）
  --jupiter-fallback {true,false}
                        对未加载 apicenext.js 的课程是否补发 jupiter 翻页轨迹（覆盖配置文件）
  --user-id ID          单账号用户 ID（配合 --tenant-name --token 用 Token 登录，可配合环境变量
                        WB_USER_ID）
  --token TOKEN         单账号登录 Token（配合 --tenant-name --user-id，可配合环境变量
                        WB_TOKEN）
  --captcha-url URL     验证码服务地址（默认 http://127.0.0.1:8765，可配合环境变量 WB_CAPTCHA_URL）
  --captcha-token TOKEN
                        验证码服务 Bearer token（可配合环境变量 WB_CAPTCHA_TOKEN）
  --debug               启用调试日志（覆盖配置文件）
  --ai-enable {true,false}
                        是否启用 AI 搜题（覆盖配置文件 [ai].enable）
  --ai-base-url URL     AI 服务 API 基础路径（覆盖配置文件 [ai].base_url）
  --ai-api-key KEY      AI 服务 API Key（覆盖配置文件 [ai].api_key）
  --ai-model NAME       AI 模型名称（覆盖配置文件 [ai].model）
  --ai-timeout SEC      AI 请求超时秒数（覆盖配置文件 [ai].timeout）
  --ai-max-retries N    AI 请求失败最大重试次数（覆盖配置文件 [ai].max_retries）
`

type valueKind int

const (
	kindString valueKind = iota
	kindInt
	kindFloat
	kindBool
	kindChoice
)

type flagSpec struct {
	kind    valueKind
	choices []string
}

var flagSpecs = map[string]flagSpec{
	"config":                 {kind: kindString},
	"data-dir":               {kind: kindString},
	"non-interactive":        {kind: kindBool},
	"study-mode":             {kind: kindChoice, choices: []string{"false", "true", "force"}},
	"exam-mode":              {kind: kindChoice, choices: []string{"false", "true", "perfect", "force"}},
	"random-answer":          {kind: kindChoice, choices: []string{"true", "false"}},
	"cdp-host":               {kind: kindString},
	"cdp-port":               {kind: kindInt},
	"max-workers":            {kind: kindInt},
	"tenant-name":            {kind: kindString},
	"username":               {kind: kindString},
	"password":               {kind: kindString},
	"study-time":             {kind: kindString},
	"video-speed":            {kind: kindFloat},
	"exam-question-time":     {kind: kindString},
	"exam-submit-match-rate": {kind: kindInt},
	"browser-path":           {kind: kindString},
	"captcha-url":            {kind: kindString},
	"captcha-token":          {kind: kindString},
	"jupiter-fallback":       {kind: kindChoice, choices: []string{"true", "false"}},
	"user-id":                {kind: kindString},
	"token":                  {kind: kindString},
	"debug":                  {kind: kindBool},
	"ai-enable":              {kind: kindChoice, choices: []string{"true", "false"}},
	"ai-base-url":            {kind: kindString},
	"ai-api-key":             {kind: kindString},
	"ai-model":               {kind: kindString},
	"ai-timeout":             {kind: kindInt},
	"ai-max-retries":         {kind: kindInt},
}

// Parse 解析 argv（不含程序名）。未知参数忽略，不接受缩写。
func Parse(argv []string) (CLI, error) {
	var c CLI
	for i := 0; i < len(argv); i++ {
		a := argv[i]
		if a == "--" {
			break
		}
		if a == "-h" || a == "--help" {
			fmt.Fprint(os.Stdout, helpText)
			return c, &StatusError{Code: 0}
		}
		if !strings.HasPrefix(a, "--") {
			continue
		}
		name := strings.TrimPrefix(a, "--")
		val := ""
		hasVal := false
		if eq := strings.IndexByte(name, '='); eq >= 0 {
			val = name[eq+1:]
			name = name[:eq]
			hasVal = true
		}
		spec, ok := flagSpecs[name]
		if !ok {
			continue
		}
		if spec.kind == kindBool {
			if hasVal {
				return c, parseFail(fmt.Sprintf("WeBan: error: argument --%s: ignored explicit argument '%s'", name, val))
			}
			if name == "non-interactive" {
				c.NonInteractive = true
			} else {
				c.Debug = true
			}
			continue
		}
		if !hasVal {
			i++
			if i >= len(argv) {
				return c, parseFail(fmt.Sprintf("WeBan: error: argument --%s: expected one argument", name))
			}
			val = argv[i]
		}
		if err := c.assign(name, val, spec); err != nil {
			return c, err
		}
	}
	return c, nil
}

func (c *CLI) assign(name, val string, spec flagSpec) error {
	switch spec.kind {
	case kindChoice:
		ok := false
		for _, item := range spec.choices {
			if val == item {
				ok = true
				break
			}
		}
		if !ok {
			return parseFail(fmt.Sprintf(
				"WeBan: error: argument --%s: invalid choice: '%s' (choose from %s)",
				name, val, quoteChoices(spec.choices),
			))
		}
		c.setString(name, val)
	case kindInt:
		n, err := strconv.Atoi(val)
		if err != nil {
			return parseFail(fmt.Sprintf("WeBan: error: argument --%s: invalid int value: '%s'", name, val))
		}
		c.setInt(name, n)
	case kindFloat:
		n, err := strconv.ParseFloat(val, 64)
		if err != nil {
			return parseFail(fmt.Sprintf("WeBan: error: argument --%s: invalid float value: '%s'", name, val))
		}
		c.VideoSpeed = &n
	default:
		c.setString(name, val)
	}
	return nil
}

func (c *CLI) setString(name, val string) {
	switch name {
	case "config":
		c.Config = &val
	case "data-dir":
		c.DataDir = &val
	case "study-mode":
		c.StudyMode = &val
	case "exam-mode":
		c.ExamMode = &val
	case "random-answer":
		c.RandomAnswer = &val
	case "cdp-host":
		c.CDPHost = &val
	case "tenant-name":
		c.TenantName = &val
	case "username":
		c.Username = &val
	case "password":
		c.Password = &val
	case "study-time":
		c.StudyTime = &val
	case "exam-question-time":
		c.ExamQuestionTime = &val
	case "browser-path":
		c.BrowserPath = &val
	case "captcha-url":
		c.CaptchaURL = &val
	case "captcha-token":
		c.CaptchaToken = &val
	case "jupiter-fallback":
		c.JupiterFallback = &val
	case "user-id":
		c.UserID = &val
	case "token":
		c.Token = &val
	case "ai-enable":
		c.AIEnable = &val
	case "ai-base-url":
		c.AIBaseURL = &val
	case "ai-api-key":
		c.AIAPIKey = &val
	case "ai-model":
		c.AIModel = &val
	}
}

func (c *CLI) setInt(name string, n int) {
	switch name {
	case "cdp-port":
		c.CDPPort = &n
	case "max-workers":
		c.MaxWorkers = &n
	case "exam-submit-match-rate":
		c.ExamSubmitMatchRate = &n
	case "ai-timeout":
		c.AITimeout = &n
	case "ai-max-retries":
		c.AIMaxRetries = &n
	}
}

func quoteChoices(items []string) string {
	parts := make([]string, len(items))
	for i, item := range items {
		parts[i] = "'" + item + "'"
	}
	return strings.Join(parts, ", ")
}

func parseFail(msg string) error {
	fmt.Fprint(os.Stderr, usageText)
	fmt.Fprintln(os.Stderr, msg)
	return &StatusError{Code: 2}
}
