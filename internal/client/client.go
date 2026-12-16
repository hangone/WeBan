package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"net"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/hangone/WeBan/internal/api"
	"github.com/hangone/WeBan/internal/course"
	"github.com/hangone/WeBan/internal/errs"
	"github.com/hangone/WeBan/internal/jsonx"
	"github.com/hangone/WeBan/internal/logx"
	"github.com/hangone/WeBan/internal/paths"
	"github.com/hangone/WeBan/internal/term"
)

type Options struct {
	TenantName, Account, Password string
	User                          map[string]any
	Log                           *logx.Logger
	CaptchaURL, CaptchaToken      string
	Debug                         bool
	AI                            map[string]any
	VideoSpeed                    float64
	JupiterFallback               bool
}

type Client struct {
	log             *logx.Logger
	api             *api.API
	tenantName      string
	tenantCode      string
	studyBase       int
	studyUpper      int
	studyForce      bool
	ExamMode        string
	videoSpeed      float64
	jupiterFallback bool
	etaCourse       map[string]*etaCourse
	etaExam         float64
	etaExamSet      bool
	ai              map[string]any
	aiKeyWarned     bool
	remote          *remoteCaptcha
	answers         answerCache
}

type etaCourse struct {
	startedAt     time.Time
	startFinished int
}

type courseCategory struct {
	chooseType int
	label      string
	need, done string
}

var courseCategories = []courseCategory{
	{3, "必修课", "requiredNum", "requiredFinishedNum"},
	{1, "推送课", "pushNum", "pushFinishedNum"},
	{2, "自选课", "optionalNum", "optionalFinishedNum"},
}

var progressFields = []string{
	"requiredNum", "requiredFinishedNum",
	"pushNum", "pushFinishedNum",
	"optionalNum", "optionalFinishedNum",
	"examNum", "examFinishedNum",
}

type answerBank map[string]map[string]struct{}

type AnswerBankError struct{ Message string }

func (e *AnswerBankError) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

type fetcher struct{ api *api.API }

func (f fetcher) Get(req course.Request) (int, []byte, error) {
	return f.api.GetRaw(req.URL, nil, req.Header, req.Drop, req.Timeout)
}

func New(opts Options) (*Client, error) {
	log := opts.Log
	if log == nil {
		log = logx.System()
	}
	tenant := strings.TrimSpace(opts.TenantName)
	var a *api.API
	if opts.User != nil && hasValue(opts.User["userId"]) && hasValue(opts.User["token"]) {
		a = api.New("", "", opts.User, opts.Debug, log)
	} else if tenant != "" && opts.Account != "" && opts.Password != "" {
		a = api.New(opts.Account, opts.Password, nil, opts.Debug, log)
	} else {
		a = api.New("", "", nil, opts.Debug, log)
	}
	c := &Client{
		log:             log,
		api:             a,
		tenantName:      tenant,
		studyBase:       20,
		studyUpper:      10,
		ExamMode:        "true",
		videoSpeed:      opts.VideoSpeed,
		jupiterFallback: opts.JupiterFallback,
		etaCourse:       map[string]*etaCourse{},
		ai:              opts.AI,
		remote:          newRemote(opts.CaptchaURL, opts.CaptchaToken),
	}
	code, err := c.lookupTenantCode()
	if err != nil {
		return nil, err
	}
	if code == "" {
		return nil, errors.New("学校代码获取失败，请检查学校全称是否正确")
	}
	c.tenantCode = code
	c.api.SetTenantCode(code)
	return c, nil
}

func (c *Client) prompt(message string) (string, error) {
	line, err := term.Ask(message)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(line), nil
}

func formatDuration(seconds float64) string {
	s := int(seconds)
	if s < 0 {
		s = 0
	}
	h, rem := s/3600, s%3600
	m, sec := rem/60, rem%60
	if h != 0 {
		return fmt.Sprintf("%dh%02dm%02ds", h, m, sec)
	}
	if m != 0 {
		return fmt.Sprintf("%dm%02ds", m, sec)
	}
	return fmt.Sprintf("%ds", sec)
}

func (c *Client) Login() (map[string]any, error) {
	if hasValue(c.api.User["userId"]) {
		return c.api.User, nil
	}
	const retryLimit = 10
	for i := 0; i < retryLimit+3; i++ {
		if i > 0 {
			c.log.Warningf("登录失败，正在重试 %d/%d 次", i, retryLimit+2)
		}
		ts := c.api.GetTimestamp(13, 0)
		verifyTime, err := strconv.ParseInt(ts, 10, 64)
		if err != nil {
			return nil, err
		}
		img, err := c.api.RandLetterImage(ts)
		if err != nil {
			return nil, err
		}
		var verifyCode string
		if i < retryLimit {
			code, err := c.remote.Text(img)
			if err != nil {
				return nil, err
			}
			verifyCode = code
			if verifyCode == "" {
				continue
			}
		} else if term.NonInteractive() {
			c.log.Error("验证码识别连续失败且处于无交互模式，无法手动输入验证码，登录失败")
			break
		} else {
			accountID := c.api.Account
			if accountID == "" {
				accountID = jsonx.String(c.api.User["userId"])
			}
			if accountID == "" {
				accountID = "unknown"
			}
			dir := paths.Join(paths.LogsDir, accountID)
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return nil, err
			}
			captchaPath := paths.Join(dir, "verify_code.png")
			if err := os.WriteFile(captchaPath, img, 0o644); err != nil {
				return nil, err
			}
			openURL("file://" + captchaPath)
			verifyCode, err = c.prompt(fmt.Sprintf("[%s] 请在 %s 查看验证码图片输入验证码：", accountID, captchaPath))
			if err != nil {
				return nil, err
			}
			if rmErr := os.Remove(captchaPath); rmErr != nil && !os.IsNotExist(rmErr) {
				// 删不掉不影响登录。
			}
		}
		res, err := c.api.Login(verifyCode, verifyTime)
		if err != nil {
			return nil, err
		}
		if detailIs(res, "67") {
			c.log.Warning("验证码识别失败，正在重试")
			continue
		}
		if hasValue(c.api.User["userId"]) {
			return c.api.User, nil
		}
		c.log.Errorf("登录出错，请检查 config.toml 内账号密码，或删除文件后重试: %s", dump(res))
		break
	}
	return nil, nil
}

func (c *Client) SimulateHomePage() error {
	guide, err := c.api.GetUserGuide()
	if err != nil {
		return err
	}
	if !jsonx.CodeOK(guide, true) {
		return errors.New("获取新手引导失败，已停止当前账号，请前往官网检查")
	}
	guideData, ok := guide["data"].(map[string]any)
	if guide["data"] == nil {
		guideData = map[string]any{}
		ok = true
	}
	if !ok {
		return errors.New("新手引导响应格式异常，已停止当前账号")
	}
	if hasValue(guideData["url"]) {
		return errors.New("请先按原登录方式进入官网完成新手引导，再运行程序")
	}

	batch := falsyStr(c.api.User["batchCode"])
	steps := []struct {
		name string
		fn   func() (map[string]any, error)
	}{
		{"协议内容", c.api.GetEbook},
		{"协议记录", c.api.EbookRecordList},
		{"轮播图", c.api.CarouselList},
		{"用户信息", c.api.MyGetInfo},
		{"项目统计", c.api.GetProjectStat},
		{"公告状态", c.api.NoticeIndex},
		{"公告列表", c.api.NoticeList},
		{"功能阀门", c.api.ListValve},
		{"租户配置", func() (map[string]any, error) { return c.api.GetSimpleConfig("") }},
		{"帮助文件", func() (map[string]any, error) { return c.api.GetHelp("") }},
		{"学习任务", c.api.ListStudyTask},
	}
	for _, step := range steps {
		res, err := step.fn()
		if err != nil {
			if isBlocked(err) {
				return err
			}
			if isNet(err) {
				c.log.Debugf("首页%s请求失败（网络异常）：%s", step.name, err.Error())
				continue
			}
			return err
		}
		if !jsonx.CodeOK(res, true) {
			c.log.Debugf("首页%s返回异常：%s", step.name, dump(res))
		}
	}

	if err := c.readMustNotices(batch); err != nil {
		return err
	}
	return c.noteQuestionnaires()
}

func (c *Client) readMustNotices(batch string) error {
	must, err := c.api.NoticeListMust(batch)
	if err != nil {
		if isBlocked(err) {
			return err
		}
		if isNet(err) {
			c.log.Debugf("必读公告流程失败（网络异常）：%s", err.Error())
			return nil
		}
		return err
	}
	notices, nerr := listOf(must, "data")
	if nerr != nil || !jsonx.CodeOK(must, true) {
		c.log.Debugf("必读公告返回异常：%s", dump(must))
		notices = nil
	}
	for _, raw := range notices {
		n, ok := raw.(map[string]any)
		if !ok {
			return fmt.Errorf("'dict' object has no attribute 'get'")
		}
		nid := getOr(n, "id", "")
		title := getOr(n, "title", "")
		ntype := getOr(n, "type", "")
		fileURL := getOr(n, "fileUrl", "")
		minRead := getOr(n, "minReadLength", 0)
		c.log.Infof("必读公告：%s（ID=%s，类型=%s，链接=%s，阅读时长=%s秒）",
			valueString(title), valueString(nid), valueString(ntype), valueString(fileURL), valueString(minRead))
		if !oneOf(ntype, 3, 4, 5) {
			if sec, ok := asFloat(minRead); ok && sec > 0 {
				if sec > 300 {
					sec = 300
				}
				time.Sleep(time.Duration(sec * float64(time.Second)))
			}
		}
		if _, err := c.api.ViewMustNotice(valueString(nid)); err != nil {
			if isBlocked(err) {
				return err
			}
			if isNet(err) {
				c.log.Debugf("确认必读公告失败（网络异常）：%s", err.Error())
				continue
			}
			return err
		}
	}
	return nil
}

func (c *Client) noteQuestionnaires() error {
	q, err := c.api.QuestionnaireListByUserID()
	if err != nil {
		if isBlocked(err) {
			return err
		}
		if isNet(err) {
			c.log.Debugf("问卷列表请求失败（网络异常）：%s", err.Error())
			return nil
		}
		return err
	}
	var qlist []any
	if s, ok := q["data"].([]any); ok {
		qlist = s
	}
	if codeIs0Default(q, "-1") && len(qlist) > 0 {
		c.log.Infof("存在 %d 个待答问卷（官方会弹窗提示，请前往网页完成）", len(qlist))
	}
	return nil
}

func (c *Client) lookupTenantCode() (string, error) {
	if c.tenantName == "" {
		c.log.Error("学校全称不能为空")
		return "", nil
	}
	list, err := c.api.GetTenantListWithLetter()
	if err != nil {
		return "", err
	}
	if codeIs0(list) {
		c.log.Info("获取学校列表成功")
	}
	var names, maybe []string
	for _, item := range jsonx.Slice(list["data"]) {
		group := jsonx.Map(item)
		for _, raw := range jsonx.Slice(group["list"]) {
			entry := jsonx.Map(raw)
			name := jsonx.String(entry["name"])
			names = append(names, name)
			if c.tenantName == strings.TrimSpace(name) {
				code := jsonx.String(entry["code"])
				c.log.Successf("找到学校代码: %s", code)
				return code, nil
			}
			if strings.Contains(name, c.tenantName) {
				maybe = append(maybe, name)
			}
		}
	}
	c.log.Error(formatStringList(names))
	c.log.Errorf("没找到你的学校代码，请检查学校全称是否正确（上面是有效的学校名称）: %s", c.tenantName)
	if len(maybe) > 0 {
		c.log.Errorf("可能的学校名称: %s", formatStringList(maybe))
	}
	return "", nil
}

func (c *Client) getProgress(userProjectID, prefix string, output bool) (map[string]any, error) {
	progress, err := c.api.ShowProgress(userProjectID)
	if err != nil {
		return nil, err
	}
	if !jsonx.CodeOK(progress, true) {
		return nil, fmt.Errorf("%s 获取进度失败，已停止当前账号", prefix)
	}
	data, ok := progress["data"].(map[string]any)
	if !ok || !hasProgressFields(data) {
		return nil, fmt.Errorf("%s 进度响应缺少必要字段，已停止当前账号", prefix)
	}
	var required, optional, push float64
	if c.studyForce {
		required = jsonx.Float(data["requiredNum"])
		optional = jsonx.Float(data["optionalNum"])
		push = jsonx.Float(data["pushNum"])
	} else {
		required = jsonx.Float(data["requiredNum"]) - jsonx.Float(data["requiredFinishedNum"])
		optional = jsonx.Float(data["optionalNum"]) - jsonx.Float(data["optionalFinishedNum"])
		push = jsonx.Float(data["pushNum"]) - jsonx.Float(data["pushFinishedNum"])
	}
	examLeft := jsonx.Float(data["examNum"]) - jsonx.Float(data["examFinishedNum"])

	finished := 0.0
	for _, cat := range courseCategories {
		finished += jsonx.Float(data[cat.done])
	}
	finishedN := int(finished)
	now := time.Now()
	state, ok := c.etaCourse[userProjectID]
	if !ok {
		state = &etaCourse{startedAt: now, startFinished: finishedN}
		c.etaCourse[userProjectID] = state
	}
	completed := finishedN - state.startFinished
	if completed < 0 {
		completed = 0
	}
	var measured float64
	hasMeasured := false
	if completed > 0 {
		elapsed := now.Sub(state.startedAt).Seconds()
		if elapsed > 900 {
			state.startedAt = now
			state.startFinished = finishedN
			completed = 0
		} else {
			measured = elapsed / float64(completed)
			hasMeasured = true
		}
	}
	theoretical := float64(c.studyBase) + float64(c.studyUpper)/2 + 6
	courseEst := theoretical
	if hasMeasured {
		trust := float64(completed) / float64(completed+10)
		courseEst = theoretical + (measured-theoretical)*trust
		if courseEst < theoretical {
			courseEst = theoretical
		}
	}
	eta := courseEst * (required + optional + push)
	if examLeft > 0 && c.ExamMode != "false" {
		examEst := 50*4.5 + 15
		if c.etaExamSet {
			examEst = c.etaExam
		}
		eta += examEst * examLeft
	}
	if eta < 0 {
		eta = 0
	}
	eta = float64(int(eta))
	if output {
		c.log.Infof("%s 进度：必修课 %s/%s，推送课 %s/%s，自选课 %s/%s，考试 %s/%s，预计剩余 %s",
			prefix,
			fmtNum(data["requiredFinishedNum"]), fmtNum(data["requiredNum"]),
			fmtNum(data["pushFinishedNum"]), fmtNum(data["pushNum"]),
			fmtNum(data["optionalFinishedNum"]), fmtNum(data["optionalNum"]),
			fmtNum(data["examFinishedNum"]), fmtNum(data["examNum"]),
			formatDuration(eta),
		)
	}
	return progress, nil
}

func (c *Client) projectList() ([]map[string]any, error) {
	myProject, err := c.api.ListMyProject(2)
	if err != nil {
		return nil, err
	}
	if !jsonx.CodeOK(myProject, true) {
		c.log.Errorf("获取任务列表失败：%s", dump(myProject))
		return nil, nil
	}
	items, err := listOf(myProject, "data")
	if err != nil {
		return nil, err
	}
	projects := make([]map[string]any, 0, len(items))
	for _, raw := range items {
		m, ok := raw.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("'dict' object has no attribute 'get'")
		}
		projects = append(projects, m)
	}
	completion, err := c.api.ListCompletion()
	if err != nil {
		return nil, err
	}
	if !jsonx.CodeOK(completion, true) {
		c.log.Errorf("获取模块完成情况失败：%s", dump(completion))
		return projects, nil
	}
	rows, err := listOf(completion, "data")
	if err != nil {
		return nil, err
	}
	showLab := false
	for _, raw := range rows {
		d, ok := raw.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("'dict' object has no attribute 'get'")
		}
		if valueString(d["module"]) == "labProject" && equalsOne(d["showable"]) {
			showLab = true
		}
	}
	if !showLab {
		return projects, nil
	}
	c.log.Info("加载实验室课程")
	lab, err := c.api.LabIndex()
	if err != nil {
		return nil, err
	}
	if !jsonx.CodeOK(lab, true) {
		c.log.Errorf("获取实验室课程失败：%s", dump(lab))
	}
	current := jsonx.Map(jsonx.Map(lab["data"])["current"])
	if len(current) > 0 {
		projects = append(projects, current)
	}
	return projects, nil
}

func projectStartable(task map[string]any) (bool, string) {
	comp := map[string]any{}
	if raw, ok := task["completion"]; ok && hasValue(raw) {
		if m, ok := raw.(map[string]any); ok {
			comp = m
		}
	}
	grey := any(2)
	if v, ok := comp["grey"]; ok {
		grey = v
	}
	active := any(1)
	if v, ok := comp["active"]; ok {
		active = v
	}
	if jsonx.Int(grey) != 1 && equalsOne(active) {
		return true, ""
	}
	if v, ok := comp["message"]; ok && hasValue(v) {
		return false, valueString(v)
	}
	if v, ok := task["studyStateLabel"]; ok && hasValue(v) {
		return false, valueString(v)
	}
	return false, ""
}

func hasProgressFields(data map[string]any) bool {
	for _, key := range progressFields {
		if _, ok := data[key]; !ok {
			return false
		}
	}
	return true
}

func isBlocked(err error) bool {
	var blocked *errs.AccountBlocked
	return errors.As(err, &blocked)
}

func isNet(err error) bool {
	if err == nil || isBlocked(err) {
		return false
	}
	var ne net.Error
	if errors.As(err, &ne) {
		return true
	}
	var dns *net.DNSError
	if errors.As(err, &dns) {
		return true
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return true
	}
	var errno syscall.Errno
	return errors.As(err, &errno)
}

func codeIs0(m map[string]any) bool {
	v, ok := m["code"]
	if !ok {
		return false
	}
	s, ok := v.(string)
	return ok && s == "0"
}

func codeIs0Default(m map[string]any, missing string) bool {
	v, ok := m["code"]
	if !ok {
		return missing == "0"
	}
	s, ok := v.(string)
	return ok && s == "0"
}

func detailIs(m map[string]any, want string) bool {
	v, ok := m["detailCode"]
	if !ok || v == nil {
		return false
	}
	return valueString(v) == want
}

func hasValue(v any) bool {
	switch t := v.(type) {
	case nil:
		return false
	case bool:
		return t
	case string:
		return t != ""
	case float64:
		return t != 0 && !math.IsNaN(t)
	case int:
		return t != 0
	case int64:
		return t != 0
	case []any:
		return len(t) > 0
	case map[string]any:
		return len(t) > 0
	default:
		return true
	}
}

func equalsOne(v any) bool {
	switch t := v.(type) {
	case float64:
		return t == 1
	case int:
		return t == 1
	case int64:
		return t == 1
	case string:
		return t == "1"
	case bool:
		return t
	default:
		return false
	}
}

func oneOf(v any, nums ...float64) bool {
	f, ok := asFloat(v)
	if !ok {
		return false
	}
	for _, n := range nums {
		if f == n {
			return true
		}
	}
	return false
}

func asFloat(v any) (float64, bool) {
	switch t := v.(type) {
	case float64:
		return t, true
	case int:
		return float64(t), true
	case int64:
		return float64(t), true
	case json.Number:
		f, err := t.Float64()
		return f, err == nil
	default:
		return 0, false
	}
}

func isCorrect1(v any) bool { return equalsOne(v) }

func isRightOK(v any) bool {
	return equalsOne(v)
}

func valueString(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case nil:
		return "None"
	case bool:
		if t {
			return "True"
		}
		return "False"
	case float64:
		return fmtNum(t)
	case int:
		return strconv.Itoa(t)
	case int64:
		return strconv.FormatInt(t, 10)
	default:
		return fmt.Sprint(t)
	}
}

func fmtNum(v any) string {
	switch t := v.(type) {
	case float64:
		if !math.IsInf(t, 0) && !math.IsNaN(t) && t == math.Trunc(t) && t <= math.MaxInt64 && t >= math.MinInt64 {
			return strconv.FormatInt(int64(t), 10)
		}
		return strconv.FormatFloat(t, 'f', -1, 64)
	case int:
		return strconv.Itoa(t)
	case nil:
		return "None"
	default:
		return valueString(v)
	}
}

func falsyStr(v any) string {
	if !hasValue(v) {
		return ""
	}
	return valueString(v)
}

func getOr(m map[string]any, key string, def any) any {
	if m == nil {
		return def
	}
	v, ok := m[key]
	if !ok {
		return def
	}
	return v
}

func listOf(m map[string]any, key string) ([]any, error) {
	if m == nil {
		return nil, fmt.Errorf("'NoneType' object has no attribute 'get'")
	}
	raw, ok := m[key]
	if !ok {
		return []any{}, nil
	}
	if raw == nil {
		return nil, fmt.Errorf("'NoneType' object is not iterable")
	}
	s, ok := raw.([]any)
	if !ok {
		return nil, fmt.Errorf("'%T' object is not iterable", raw)
	}
	return s, nil
}

func formatStringList(items []string) string {
	parts := make([]string, len(items))
	for i, s := range items {
		r := strings.ReplaceAll(s, `\`, `\\`)
		r = strings.ReplaceAll(r, "'", `\'`)
		parts[i] = "'" + r + "'"
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

func dump(v any) string {
	var buf strings.Builder
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return fmt.Sprint(v)
	}
	return strings.TrimRight(buf.String(), "\n")
}

func openURL(raw string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", raw)
	case "darwin":
		cmd = exec.Command("open", raw)
	default:
		cmd = exec.Command("xdg-open", raw)
	}
	_ = cmd.Start()
}

func sleepSec(sec float64) error {
	if sec == 0 {
		return nil
	}
	if sec < 0 {
		return fmt.Errorf("sleep length must be non-negative")
	}
	time.Sleep(time.Duration(sec * float64(time.Second)))
	return nil
}

func roundToEven(x float64) int {
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return 0
	}
	neg := x < 0
	if neg {
		x = -x
	}
	i, frac := math.Modf(x)
	n := int(i)
	if frac > 0.5 || (frac == 0.5 && n%2 == 1) {
		n++
	}
	if neg {
		return -n
	}
	return n
}

func randUpTo(n int) (int, error) {
	if n < 0 {
		return 0, fmt.Errorf("empty range for randrange()")
	}
	if n == 0 {
		return 0, nil
	}
	return rand.IntN(n + 1), nil
}
