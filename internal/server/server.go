package server

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/hangone/WeBan/internal/logx"
	"github.com/hangone/WeBan/internal/paths"
)

const (
	maxBodyBytes      = 8 * 1024
	maxQueryBodyBytes = 64 * 1024
	maxMatchBodyBytes = 1 << 20
	maxTextBodyBytes  = maxImageBytes*2 + 4*1024
	usageBrief        = "usage: server [-h] [--host HOST] [--port PORT] [--token TOKEN]\n              [--rate-limit RATE_LIMIT]\n"
	helpText          = usageBrief + "\nWeBan 验证码识别服务\n\noptions:\n  -h, --help            show this help message and exit\n  --host HOST\n  --port PORT\n  --token TOKEN         Bearer token；对外监听时必填（也可用 WB_TOKEN）\n  --rate-limit RATE_LIMIT\n                        每个 IP 每分钟最大请求数，0 表示不限\n"
)

type statusError struct {
	msg    string
	status int
}

func (e *statusError) Error() string { return e.msg }

func httpErr(msg string, status int) *statusError {
	if status == 0 {
		status = 400
	}
	return &statusError{msg: msg, status: status}
}

func errf(f string, a ...any) error { return fmt.Errorf(f, a...) }

var logMu sync.Mutex

func logMessage(level, format string, args ...any) {
	now := time.Now()
	logMu.Lock()
	fmt.Fprintf(os.Stderr, "%s,%03d %s %s\n", now.Format("2006-01-02 15:04:05"), now.Nanosecond()/1e6, level, fmt.Sprintf(format, args...))
	logMu.Unlock()
}

func boolString(v bool) string {
	if v {
		return "True"
	}
	return "False"
}

func appendJSON(dst []byte, v any) []byte {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return append(dst, "null"...)
	}
	return append(dst, bytes.TrimRight(buf.Bytes(), "\n")...)
}

type serverConfig struct {
	Host  string
	Port  int
	Token string
	Rate  int
}

func Main(argv []string) int {
	port, err := envInt("WB_PORT", 8765)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ValueError: invalid literal for int() with base 10: '%s'\n", err.Error())
		return 1
	}
	rate, err := envInt("WB_RATE_LIMIT", 60)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ValueError: invalid literal for int() with base 10: '%s'\n", err.Error())
		return 1
	}
	cfg, code, ok := parseArgs(argv, envString("WB_HOST", "127.0.0.1"), port, envString("WB_TOKEN", ""), rate)
	if !ok {
		return code
	}
	if err := paths.Init(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	bank.setPath(paths.BundleAnswerPath)
	bank.load(true)
	runTS := time.Now().Format("20060102-150405")
	if err := logx.Init(paths.LogsDir, runTS); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	browserPath, cdpHost, cdpPort, err := resolveBrowser("", "", 0)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if cdpHost != "" {
		logMessage("INFO", "captcha browser cdp %s:%d", cdpHost, cdpPort)
	} else {
		logMessage("INFO", "captcha browser %s", browserPath)
	}

	ln, err := net.Listen("tcp", net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port)))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	tcp, _ := ln.Addr().(*net.TCPAddr)
	shownHost, shownPort := cfg.Host, cfg.Port
	if tcp != nil {
		shownHost = tcp.IP.String()
		shownPort = tcp.Port
	}
	rateText := strconv.Itoa(cfg.Rate)
	if cfg.Rate == 0 {
		rateText = "unlimited"
	}
	tokenText := "off"
	if cfg.Token != "" {
		tokenText = "on"
	}
	logMessage("INFO", "captcha server on http://%s:%d (token=%s, rate=%s/min)", shownHost, shownPort, tokenText, rateText)

	srv := &http.Server{Handler: newHandler(cfg, browserPath, cdpHost, cdpPort)}
	errCh := make(chan error, 1)
	go func() { errCh <- srv.Serve(ln) }()
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt)
	defer signal.Stop(sig)
	select {
	case <-sig:
		logMessage("INFO", "stopping")
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
		return 0
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		return 0
	}
}

func envString(key, def string) string {
	if v, ok := os.LookupEnv(key); ok {
		return v
	}
	return def
}

func envInt(key string, def int) (int, error) {
	v, ok := os.LookupEnv(key)
	if !ok {
		return def, nil
	}
	n, err := parseDecimal(v)
	if err != nil {
		return 0, errf("%s", v)
	}
	return n, nil
}

func parseDecimal(s string) (int, error) {
	if s == "" {
		return 0, errf("invalid")
	}
	neg := false
	if s[0] == '+' || s[0] == '-' {
		neg = s[0] == '-'
		s = s[1:]
		if s == "" {
			return 0, errf("invalid")
		}
	}
	var b strings.Builder
	prevUnderscore := true
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '_' {
			if prevUnderscore || i == len(s)-1 {
				return 0, errf("invalid")
			}
			prevUnderscore = true
			continue
		}
		if c < '0' || c > '9' {
			return 0, errf("invalid")
		}
		prevUnderscore = false
		b.WriteByte(c)
	}
	n, err := strconv.ParseInt(b.String(), 10, 64)
	if err != nil {
		return 0, err
	}
	if neg {
		n = -n
	}
	if int64(int(n)) != n {
		return 0, errf("invalid")
	}
	return int(n), nil
}

func parseArgs(argv []string, host string, port int, token string, rate int) (serverConfig, int, bool) {
	cfg := serverConfig{Host: host, Port: port, Token: token, Rate: rate}
	for i := 0; i < len(argv); i++ {
		a := argv[i]
		if a == "--" {
			if i+1 < len(argv) {
				return cfg, argErr("unrecognized arguments: %s", strings.Join(argv[i+1:], " ")), false
			}
			break
		}
		if a == "-h" || a == "--help" {
			fmt.Fprint(os.Stdout, helpText)
			return cfg, 0, false
		}
		if !strings.HasPrefix(a, "--") || a == "--" {
			return cfg, argErr("unrecognized arguments: %s", a), false
		}
		name := a
		val := ""
		hasVal := false
		if eq := strings.IndexByte(a, '='); eq >= 0 {
			name = a[:eq]
			val = a[eq+1:]
			hasVal = true
		}
		switch name {
		case "--host", "--port", "--token", "--rate-limit":
		default:
			return cfg, argErr("unrecognized arguments: %s", a), false
		}
		if !hasVal {
			i++
			if i >= len(argv) {
				return cfg, argErr("argument %s: expected one argument", name), false
			}
			val = argv[i]
		}
		switch name {
		case "--host":
			cfg.Host = val
		case "--token":
			cfg.Token = val
		case "--port":
			n, err := parseDecimal(val)
			if err != nil {
				return cfg, argErr("argument --port: invalid int value: '%s'", val), false
			}
			cfg.Port = n
		case "--rate-limit":
			n, err := parseDecimal(val)
			if err != nil {
				return cfg, argErr("argument --rate-limit: invalid int value: '%s'", val), false
			}
			cfg.Rate = n
		}
	}
	if cfg.Host != "127.0.0.1" && cfg.Host != "localhost" && cfg.Host != "::1" && cfg.Token == "" {
		return cfg, argErr("监听非回环地址时必须设置 --token，否则任何人都能白嫖识别算力"), false
	}
	return cfg, 0, true
}

func argErr(format string, args ...any) int {
	fmt.Fprint(os.Stderr, usageBrief)
	fmt.Fprintf(os.Stderr, "server: error: "+format+"\n", args...)
	return 2
}

type limiter struct {
	perMin    int
	mu        sync.Mutex
	hits      map[string][]time.Time
	lastSweep time.Time
}

func (l *limiter) allow(key string) bool {
	if l.perMin <= 0 {
		return true
	}
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.hits == nil {
		l.hits = map[string][]time.Time{}
	}
	if l.lastSweep.IsZero() || now.Sub(l.lastSweep) >= time.Minute {
		for k, times := range l.hits {
			if len(times) == 0 || now.Sub(times[len(times)-1]) >= time.Minute {
				delete(l.hits, k)
			}
		}
		l.lastSweep = now
	}
	old := l.hits[key]
	window := make([]time.Time, 0, len(old)+1)
	for _, t := range old {
		if now.Sub(t) < time.Minute {
			window = append(window, t)
		}
	}
	if len(window) >= l.perMin {
		l.hits[key] = window
		return false
	}
	l.hits[key] = append(window, now)
	return true
}

type handler struct {
	token       string
	lim         *limiter
	browserPath string
	cdpHost     string
	cdpPort     int
}

func newHandler(cfg serverConfig, browserPath, cdpHost string, cdpPort int) *handler {
	return &handler{
		token:       cfg.Token,
		lim:         &limiter{perMin: cfg.Rate},
		browserPath: browserPath,
		cdpHost:     cdpHost,
		cdpPort:     cdpPort,
	}
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path
	switch r.Method {
	case http.MethodGet:
		switch path {
		case "/health":
			writeJSON(w, 200, healthBody())
		case "/answer/stats":
			if !h.authorized(r) {
				writeErr(w, 401, "鉴权失败")
				return
			}
			n := bank.load(false)
			writeJSON(w, 200, statsBody(n))
		default:
			writeErr(w, 404, "not found")
		}
	case http.MethodPost:
		switch path {
		case "/captcha/point", "/captcha/text", "/captcha/exam", "/captcha/course", "/answer/query", "/answer/match":
			if !h.allow(w, r) {
				return
			}
			h.post(w, r, path)
		default:
			writeErr(w, 404, "not found")
		}
	default:
		writeErr(w, 404, "not found")
	}
}

func healthBody() map[string]any {
	return ordered(func(b *[]byte) {
		*b = append(*b, `{"ok":true,"service":"weban-server","answerBank":`...)
		*b = strconv.AppendInt(*b, int64(bank.size()), 10)
		*b = append(*b, `,"answerFile":`...)
		*b = appendJSON(*b, filepath.Base(paths.BundleAnswerPath))
		*b = append(*b, '}')
	})
}

func statsBody(n int) map[string]any {
	return ordered(func(b *[]byte) {
		*b = append(*b, `{"ok":true,"count":`...)
		*b = strconv.AppendInt(*b, int64(n), 10)
		*b = append(*b, `,"file":`...)
		*b = appendJSON(*b, filepath.Base(paths.BundleAnswerPath))
		*b = append(*b, `,"error":`...)
		*b = appendJSON(*b, bank.errorText())
		*b = append(*b, '}')
	})
}

type rawMsg struct{ raw []byte }

func (m rawMsg) MarshalJSON() ([]byte, error) {
	if len(m.raw) == 0 {
		return []byte("null"), nil
	}
	return m.raw, nil
}

func ordered(build func(*[]byte)) map[string]any {
	var b []byte
	build(&b)
	return map[string]any{"__raw": rawMsg{b}}
}

func (h *handler) authorized(r *http.Request) bool {
	if h.token == "" {
		return true
	}
	return subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+h.token)) == 1
}

func (h *handler) allow(w http.ResponseWriter, r *http.Request) bool {
	if !h.authorized(r) {
		writeErr(w, 401, "鉴权失败")
		return false
	}
	if !h.lim.allow(clientIP(r)) {
		writeErr(w, 429, "请求过于频繁")
		return false
	}
	return true
}

func clientIP(r *http.Request) string {
	if r.RemoteAddr == "" {
		return "unknown"
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil || host == "" {
		return r.RemoteAddr
	}
	return host
}

func (h *handler) post(w http.ResponseWriter, r *http.Request, path string) {
	limit := maxBodyBytes
	switch path {
	case "/captcha/text":
		limit = maxTextBodyBytes
	case "/answer/match":
		limit = maxMatchBodyBytes
	case "/answer/query":
		limit = maxQueryBodyBytes
	}
	body, err := readBody(r, limit)
	if err != nil {
		writeStatus(w, err)
		return
	}
	var status int
	var payload any
	switch path {
	case "/captcha/point":
		status, payload, err = handlePoint(body)
	case "/captcha/text":
		status, payload, err = handleText(body)
	case "/captcha/exam":
		status, payload, err = h.solveExam(body)
	case "/captcha/course":
		status, payload, err = h.solveCourse(body)
	case "/answer/query":
		status, payload, err = handleQuery(body)
	default:
		status, payload, err = handleMatch(body)
	}
	if err != nil {
		writeStatus(w, err)
		return
	}
	writeJSON(w, status, payload)
}

func writeStatus(w http.ResponseWriter, err error) {
	var he *statusError
	if errors.As(err, &he) {
		writeErr(w, he.status, he.msg)
		return
	}
	logMessage("ERROR", "识别异常")
	fmt.Fprintf(os.Stderr, "%v\n", err)
	debug.PrintStack()
	writeErr(w, 500, "识别异常: "+err.Error())
}

func readBody(r *http.Request, limit int) (map[string]any, error) {
	length := r.Header.Get("Content-Length")
	if length == "" {
		if r.ContentLength > 0 {
			length = strconv.FormatInt(r.ContentLength, 10)
		} else {
			length = "0"
		}
	}
	if !digitsOnly(length) {
		return nil, httpErr("Content-Length 非法", 400)
	}
	if len(length) > 7 {
		return nil, httpErr("请求体过大", 413)
	}
	size, err := strconv.Atoi(length)
	if err != nil {
		return nil, httpErr("Content-Length 非法", 400)
	}
	if size <= 0 {
		return nil, httpErr("请求体为空", 400)
	}
	if size > limit {
		return nil, httpErr("请求体过大", 413)
	}
	buf := make([]byte, size)
	n, err := io.ReadFull(r.Body, buf)
	if err == io.ErrUnexpectedEOF || err == io.EOF {
		buf = buf[:n]
		err = nil
	}
	if err != nil {
		return nil, httpErr("请求体不是合法 JSON", 400)
	}
	dec := json.NewDecoder(bytes.NewReader(buf))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, httpErr("请求体不是合法 JSON", 400)
	}
	if dec.More() {
		return nil, httpErr("请求体不是合法 JSON", 400)
	}
	m, ok := v.(map[string]any)
	if !ok {
		return nil, httpErr("请求体必须是 JSON 对象", 400)
	}
	return m, nil
}

func handlePoint(body map[string]any) (int, any, error) {
	bg, okBg := firstTruthy(body["bg"], body["bgUrl"])
	ans, okAns := firstTruthy(body["ans"], body["ansUrl"])
	if !okBg || !okAns {
		return 0, nil, httpErr("需要同时提供 bg 和 ans 图片地址", 400)
	}
	result, err := solvePoint(valueString(bg), valueString(ans))
	if err != nil {
		return 0, nil, err
	}
	logMessage("INFO", "point ok=%s missing=%d size=%dx%d %dms", boolString(result.OK), result.Missing, result.Width, result.Height, result.ElapsedMs)
	status := 200
	if !result.OK {
		status = 422
	}
	return status, result, nil
}

func handleText(body map[string]any) (int, any, error) {
	dataRaw, hasData := firstTruthy(body["dataUrl"])
	urlRaw, hasURL := firstTruthy(body["image"], body["url"], body["img"])
	if !hasData && !hasURL {
		return 0, nil, httpErr("需要提供 image 地址或 dataUrl", 400)
	}
	var result textResult
	var err error
	if hasData {
		result, err = solveText("", valueString(dataRaw))
	} else {
		result, err = solveText(valueString(urlRaw), "")
	}
	if err != nil {
		return 0, nil, err
	}
	logMessage("INFO", "text ok=%s code=%s %dms", boolString(result.OK), result.Code, result.ElapsedMs)
	status := 200
	if !result.OK {
		status = 422
	}
	return status, result, nil
}

func handleQuery(body map[string]any) (int, any, error) {
	title := orText(body["title"])
	if title == "" {
		return 0, nil, httpErr("需要提供 title（题目文本）", 400)
	}
	result, err := bank.pick(title, optionTexts(body))
	if err != nil {
		return 0, nil, err
	}
	matched := "None"
	if result.Hit {
		matched = result.MatchedBy
	}
	logMessage("INFO", "answer query hit=%s matchedBy=%s", boolString(result.Hit), matched)
	status := 200
	if !result.Hit {
		status = 404
	}
	return status, result, nil
}

func handleMatch(body map[string]any) (int, any, error) {
	items, ok := body["items"].([]any)
	if !ok || len(items) == 0 {
		return 0, nil, httpErr("需要提供 items 数组", 400)
	}
	if len(items) > 200 {
		return 0, nil, httpErr("单次最多 200 题", 413)
	}
	results := make([]pick, 0, len(items))
	var index answerIndex
	hits := 0
	for _, item := range items {
		m, ok := item.(map[string]any)
		if !ok {
			results = append(results, pick{ID: json.RawMessage("null")})
			continue
		}
		var r pick
		title := orText(m["title"])
		if title != "" {
			if index == nil {
				index = bank.snapshot()
			}
			var err error
			r, err = index.pick(title, optionTexts(m))
			if err != nil {
				return 0, nil, err
			}
		}
		r.ID = appendJSON(nil, m["id"])
		if r.Hit {
			hits++
		}
		results = append(results, r)
	}
	logMessage("INFO", "answer match %d/%d", hits, len(results))
	bodyJSON := matchResponse{OK: true, Total: len(results), Hits: hits, Results: results}
	return 200, rawMsg{appendJSON(nil, bodyJSON)}, nil
}

type matchResponse struct {
	OK      bool   `json:"ok"`
	Total   int    `json:"total"`
	Hits    int    `json:"hits"`
	Results []pick `json:"results"`
}

type errBody struct {
	OK    bool   `json:"ok"`
	Error string `json:"error"`
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, errBody{OK: false, Error: msg})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	var buf bytes.Buffer
	if raw, ok := v.(rawMsg); ok {
		buf.Write(raw.raw)
	} else if m, ok := v.(map[string]any); ok {
		if raw, ok := m["__raw"].(rawMsg); ok {
			buf.Write(raw.raw)
		}
	}
	if buf.Len() == 0 {
		enc := json.NewEncoder(&buf)
		enc.SetEscapeHTML(false)
		_ = enc.Encode(v)
	}
	b := bytes.TrimRight(buf.Bytes(), "\n")
	hdr := w.Header()
	hdr.Set("Content-Type", "application/json; charset=utf-8")
	hdr.Set("Cache-Control", "no-store")
	hdr.Set("Server", "WeBanCaptcha/1.0")
	hdr.Set("Content-Length", strconv.Itoa(len(b)))
	w.WriteHeader(status)
	_, _ = w.Write(b)
}
