package api

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode"

	"github.com/hangone/WeBan/internal/errs"
	"github.com/hangone/WeBan/internal/logx"
)

const (
	baseURL             = "https://weiban.mycourse.cn"
	chromeUA            = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/148.0.0.0 Safari/537.36"
	defaultTimeout      = 30 * time.Second
	dialTimeout         = 9050 * time.Millisecond
	transportRetryLimit = 3
	transportRetryDelay = time.Second
	mainOrigin          = "https://weiban.mycourse.cn"
	mainReferer         = "https://weiban.mycourse.cn/"
	mainCT              = "application/x-www-form-urlencoded;charset=utf8"
	formCT              = "application/x-www-form-urlencoded; charset=UTF-8"
	formCTSpace         = "application/x-www-form-urlencoded; charset=UTF-8"

	loginExpiredMessage  = "登录已失效，请按原方式重新登录"
	multiLoginMessage    = "系统检测到您的账号在多个设备上尝试同时登录，为了保障您的账号和数据安全，请勿在多台设备上同时登录，感谢您的理解和配合！"
	accountLockedMessage = "系统检测到你的学习行为异常，账号将暂停学习1小时，账号锁定1小时后请按原方式重新进入平台"

	mcwkOrigin  = "https://mcwk.mycourse.cn"
	mcwkReferer = "https://mcwk.mycourse.cn/"
)

type API struct {
	Account, Password, TenantCode string
	User                          map[string]any
	Log                           *logx.Logger
	Debug                         bool

	headers http.Header
	client  *http.Client
	bare    *http.Client
	sleep   func(time.Duration)
}

func New(account, password string, user map[string]any, debug bool, log *logx.Logger) *API {
	if user == nil {
		user = map[string]any{"userId": "", "token": ""}
	}
	h := make(http.Header)
	h.Set("User-Agent", chromeUA)
	h.Set("Accept", "application/json, text/plain, */*")
	h.Set("Accept-Language", "zh-CN,zh;q=0.9")
	tok := ""
	if v, ok := user["token"]; ok && v != nil {
		tok = formScalar(v)
	}
	h.Set("X-Token", tok)
	tr := newTransport()
	bareTr := newTransport()
	// 题库下载只有 User-Agent，不让 Transport 再加 Accept-Encoding。
	bareTr.DisableCompression = true
	jar, _ := cookiejar.New(nil)
	return &API{
		Account:  account,
		Password: password,
		User:     user,
		Log:      log,
		Debug:    debug,
		headers:  h,
		client:   &http.Client{Transport: tr, Jar: jar},
		bare:     &http.Client{Transport: bareTr},
		sleep:    time.Sleep,
	}
}

func (a *API) SetTenantCode(code string) { a.TenantCode = code }

func (a *API) GetTimestamp(intLen, fracLen int) string { return timestamp(intLen, fracLen) }

// GetRaw 在会话默认头上覆盖 header，再删除 drop。query 附加到 URL。timeout<=0 用 30s。不检查业务状态码。
func (a *API) GetRaw(rawURL string, query url.Values, header map[string]string, drop []string, timeout time.Duration) (int, []byte, error) {
	return a.roundTrip(&call{
		method:   http.MethodGet,
		url:      rawURL,
		query:    valuesToKV(query),
		header:   header,
		drop:     drop,
		timeout:  timeout,
		logQuery: len(query) > 0,
	})
}

type call struct {
	method         string
	url            string
	query          []kv
	body           []byte
	header         map[string]string
	drop           []string
	timeout        time.Duration
	retryTransport bool
	autoForm       bool
	logQuery       bool
	logData        []kv
	logDataOn      bool
	logJSON        []kv
	logJSONOn      bool
}

func newTransport() *http.Transport {
	d := &net.Dialer{Timeout: dialTimeout}
	return &http.Transport{
		Proxy:       proxyFromEnv,
		DialContext: d.DialContext,
		// 零值会被当成 10s。握手跟单次 context 走，避免盖过 GetRaw 传入的超时。
		TLSHandshakeTimeout: time.Hour,
		// 空 map 禁用 HTTP/2，保持 HTTP/1.1 请求。
		TLSNextProto: map[string]func(string, *tls.Conn) http.RoundTripper{},
	}
}

func proxyFromEnv(req *http.Request) (*url.URL, error) {
	if req != nil && req.URL != nil && isLocalHost(req.URL.Host) {
		return nil, nil
	}
	return http.ProxyFromEnvironment(req)
}

func stripPort(host string) string {
	h := strings.ToLower(strings.TrimSpace(host))
	if strings.HasPrefix(h, "[") {
		rest := h[1:]
		if i := strings.IndexByte(rest, ']'); i >= 0 {
			return rest[:i]
		}
		return rest
	}
	if strings.Count(h, ":") == 1 {
		return strings.SplitN(h, ":", 2)[0]
	}
	if strings.Count(h, ":") > 2 {
		i := strings.LastIndex(h, ":")
		if i >= 0 && isDigits(h[i+1:]) {
			return h[:i]
		}
	}
	return h
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func isLocalHost(host string) bool {
	h := stripPort(host)
	if h == "" {
		return false
	}
	if h == "localhost" || h == "host.docker.internal" {
		return true
	}
	ip := net.ParseIP(h)
	if ip == nil {
		return false
	}
	var nets []*net.IPNet
	if strings.Contains(h, ":") {
		ip = ip.To16()
		nets = ipv6Local
	} else {
		ip = ip.To4()
		nets = ipv4Local
	}
	if ip == nil {
		return false
	}
	for _, n := range nets {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

var (
	ipv4Local = []*net.IPNet{
		mustCIDR("127.0.0.0/8"),
		mustCIDR("10.0.0.0/8"),
		mustCIDR("172.16.0.0/12"),
		mustCIDR("192.168.0.0/16"),
		mustCIDR("169.254.0.0/16"),
	}
	ipv6Local = []*net.IPNet{
		mustCIDR("::1/128"),
		mustCIDR("fc00::/7"),
		mustCIDR("fe80::/10"),
	}
)

func mustCIDR(s string) *net.IPNet {
	_, n, err := net.ParseCIDR(s)
	if err != nil {
		panic(err)
	}
	return n
}

func (a *API) roundTrip(c *call) (int, []byte, error) {
	finalURL, err := buildURL(c.url, c.query)
	if err != nil {
		a.logTransport(c.method, c.url, err)
		return 0, nil, err
	}
	a.logRequest(c)
	timeout := c.timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	for attempt := 0; ; attempt++ {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		var rdr io.Reader
		if c.body != nil {
			rdr = bytes.NewReader(c.body)
		}
		req, err := http.NewRequestWithContext(ctx, c.method, finalURL, rdr)
		if err != nil {
			cancel()
			a.logTransport(c.method, c.url, err)
			return 0, nil, err
		}
		req.Header = a.mergeHeaders(c)
		resp, err := a.client.Do(req)
		if err != nil {
			if resp != nil && resp.Body != nil {
				resp.Body.Close()
			}
			cancel()
			if c.retryTransport && attempt < transportRetryLimit && retryableTransportError(err) {
				a.waitTransportRetry(c, err, attempt)
				continue
			}
			a.logTransport(c.method, c.url, err)
			return 0, nil, err
		}
		b, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		cancel()
		if readErr != nil {
			if c.retryTransport && attempt < transportRetryLimit && retryableTransportError(readErr) {
				a.waitTransportRetry(c, readErr, attempt)
				continue
			}
			a.logTransport(c.method, c.url, readErr)
			return 0, nil, readErr
		}
		a.logResponse(c.method, c.url, resp.StatusCode, resp.Header, b)
		return resp.StatusCode, b, nil
	}
}

func retryableTransportError(err error) bool {
	if err == nil || errors.Is(err, context.Canceled) {
		return false
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, io.ErrUnexpectedEOF) {
		return true
	}
	var netErr net.Error
	if errors.As(err, &netErr) && (netErr.Timeout() || netErr.Temporary()) {
		return true
	}
	return errors.Is(err, syscall.ECONNABORTED) ||
		errors.Is(err, syscall.ECONNREFUSED) ||
		errors.Is(err, syscall.ECONNRESET) ||
		errors.Is(err, syscall.EPIPE)
}

func (a *API) waitTransportRetry(c *call, err error, attempt int) {
	delay := transportRetryDelay * time.Duration(1<<attempt)
	if a.Log != nil {
		a.Log.Warningf("%s %s 请求异常，%s 后重试（第 %d/%d 次）：%s", c.method, c.url, delay, attempt+1, transportRetryLimit, err)
	}
	if a.sleep != nil {
		a.sleep(delay)
		return
	}
	time.Sleep(delay)
}

func buildURL(raw string, query []kv) (string, error) {
	if len(query) == 0 {
		return raw, nil
	}
	enc := encodeForm(query)
	switch {
	case strings.HasSuffix(raw, "?"), strings.HasSuffix(raw, "&"):
		return raw + enc, nil
	case strings.Contains(raw, "?"):
		return raw + "&" + enc, nil
	default:
		return raw + "?" + enc, nil
	}
}

func (a *API) mergeHeaders(c *call) http.Header {
	h := a.headers.Clone()
	if h == nil {
		h = make(http.Header)
	}
	for k, v := range c.header {
		h.Set(k, v)
	}
	for _, k := range c.drop {
		h.Del(k)
	}
	if c.autoForm && len(c.body) > 0 && h.Get("Content-Type") == "" {
		h.Set("Content-Type", formCT)
	}
	return h
}

func (a *API) logRequest(c *call) {
	if a == nil || a.Log == nil || !a.Debug || !strings.Contains(c.url, "mycourse.cn") {
		return
	}
	parts := []string{c.method + " " + c.url}
	if c.logQuery {
		parts = append(parts, "params="+formatLogFields(c.query))
	}
	if c.logDataOn {
		parts = append(parts, "data="+formatLogFields(c.logData))
	}
	if c.logJSONOn {
		parts = append(parts, "json="+formatLogFields(c.logJSON))
	}
	a.Log.Debug(strings.Join(parts, " | "))
}

func (a *API) logResponse(method, rawURL string, status int, hdr http.Header, body []byte) {
	if a == nil || a.Log == nil || !a.Debug || !strings.Contains(rawURL, "mycourse.cn") {
		return
	}
	ct := ""
	if hdr != nil {
		ct = hdr.Get("Content-Type")
	}
	low := strings.ToLower(ct)
	textual := ct != "" && (strings.HasPrefix(low, "text/") || strings.HasPrefix(low, "application/json") || strings.HasPrefix(low, "application/javascript"))
	if !textual {
		shown := ct
		if shown == "" {
			shown = "unknown"
		}
		a.Log.Debugf("%s %s | status=%d | content-type=%s | body=%d bytes (binary, skipped)", method, rawURL, status, shown, len(body))
		return
	}
	a.Log.Debugf("%s %s | status=%d | response=%s", method, rawURL, status, string(body))
}

func (a *API) logTransport(method, rawURL string, err error) {
	if a == nil || a.Log == nil || err == nil {
		return
	}
	a.Log.Errorf("%s %s 请求异常: %s", method, rawURL, err.Error())
}

func mainHeaders() map[string]string {
	return map[string]string{
		"Origin":       mainOrigin,
		"Referer":      mainReferer,
		"Content-Type": mainCT,
	}
}

func (a *API) postDecode(c *call) (map[string]any, error) {
	status, b, err := a.roundTrip(c)
	if err != nil {
		return nil, err
	}
	return decodeAPI(status, b)
}

func (a *API) postPharos(endpoint string, data []kv, intLen, fracLen int) (map[string]any, error) {
	return a.postPharosOpt(endpoint, data, intLen, fracLen, false)
}

func (a *API) postPharosRead(endpoint string, data []kv, intLen, fracLen int) (map[string]any, error) {
	return a.postPharosOpt(endpoint, data, intLen, fracLen, true)
}

func (a *API) postPharosOpt(endpoint string, data []kv, intLen, fracLen int, retry bool) (map[string]any, error) {
	bodyFields := a.withTenant(data)
	q := []kv{{"timestamp", timestamp(intLen, fracLen)}}
	return a.postDecode(&call{
		method:         http.MethodPost,
		url:            baseURL + endpoint,
		query:          q,
		body:           []byte(encodeForm(bodyFields)),
		header:         mainHeaders(),
		retryTransport: retry,
		logQuery:       true,
		logData:        bodyFields,
		logDataOn:      true,
	})
}

func (a *API) withTenant(data []kv) []kv {
	out := append([]kv(nil), data...)
	if !hasKV(out, "tenantCode") {
		out = append(out, kv{"tenantCode", a.TenantCode})
	}
	if !hasKV(out, "userId") && a != nil && a.User != nil {
		if v, ok := a.User["userId"]; ok && isTruthy(v) {
			out = append(out, kv{"userId", formScalar(v)})
		}
	}
	return out
}

func decodeAPI(status int, body []byte) (map[string]any, error) {
	if err := checkHTTP(status, body); err != nil {
		return nil, err
	}
	v, err := decodeJSONBody(body)
	if err != nil {
		return nil, errors.New("接口响应不是有效的 JSON，已停止当前账号")
	}
	return checkAccount(v)
}

func decodeFinish(status int, body []byte) (map[string]any, error) {
	if err := checkHTTP(status, body); err != nil {
		return nil, err
	}
	v, err := decodeJSONBody(body)
	if err != nil {
		text := string(body)
		s := strings.Index(text, "(")
		e := strings.LastIndex(text, ")")
		if s != -1 && e != -1 {
			if s+1 < e {
				text = text[s+1 : e]
			} else {
				text = ""
			}
		}
		v, err = decodeJSONBody([]byte(text))
		if err != nil {
			return nil, errors.New("完课接口响应不是有效的 JSON/JSONP，已停止当前账号")
		}
	}
	return checkAccount(v)
}

func decodeJSONBody(body []byte) (any, error) {
	var v any
	if err := json.Unmarshal(body, &v); err != nil {
		return nil, err
	}
	if s, ok := v.(string); ok {
		text := strings.TrimSpace(s)
		if text != "" {
			var inner any
			if err := json.Unmarshal([]byte(text), &inner); err == nil {
				v = inner
			}
		}
	}
	return v, nil
}

func checkHTTP(status int, body []byte) error {
	text := string(body)
	trimmed := strings.TrimLeftFunc(text, unicode.IsSpace)
	locked := strings.Contains(text, "Account locked")
	if status == 701 || (strings.HasPrefix(trimmed, "<") && locked) {
		return &errs.AccountBlocked{Message: accountLockedMessage}
	}
	switch status {
	case 403:
		return &errs.AccountBlocked{Message: multiLoginMessage}
	case 401, 463:
		return &errs.AccountBlocked{Message: loginExpiredMessage}
	}
	if status < 200 || status >= 300 {
		return fmt.Errorf("接口请求失败（HTTP %d），已停止当前账号", status)
	}
	return nil
}

func checkAccount(v any) (map[string]any, error) {
	result, ok := v.(map[string]any)
	if !ok {
		return nil, errors.New("接口响应格式异常：预期为 JSON 对象，已停止当前账号")
	}
	var wrapped map[string]any
	payloads := []map[string]any{result}
	if w, exists := result["result"]; exists {
		if wm, ok := w.(map[string]any); ok {
			wrapped = wm
			payloads = append(payloads, wm)
		}
	}
	for _, p := range payloads {
		detail := fieldString(p, "detailCode")
		msg := fieldString(p, "msg")
		message := fieldString(p, "message")
		if detail == "-105" {
			return nil, &errs.AccountBlocked{Message: loginExpiredMessage}
		}
		hit := detail == "701" || detail == "10018"
		if !hit {
			for _, text := range []string{msg, message} {
				if strings.Contains(text, "Account locked") || strings.Contains(text, "行为存在异常") || strings.Contains(text, "学习行为异常") {
					hit = true
					break
				}
			}
		}
		if hit {
			return nil, &errs.AccountBlocked{Message: accountMessage(p, detail)}
		}
	}
	if wrapped != nil {
		return wrapped, nil
	}
	return result, nil
}

func fieldString(p map[string]any, key string) string {
	v, ok := p[key]
	if !ok {
		return ""
	}
	return formScalar(v)
}

func accountMessage(p map[string]any, detail string) string {
	if detail == "701" {
		return accountLockedMessage
	}
	if v, ok := p["msg"]; ok && isTruthy(v) {
		if s, ok := v.(string); ok {
			return s
		}
		return formScalar(v)
	}
	if v, ok := p["message"]; ok && isTruthy(v) {
		if s, ok := v.(string); ok {
			return s
		}
		return formScalar(v)
	}
	return "detailCode=" + detail
}

func valuesToKV(v url.Values) []kv {
	if len(v) == 0 {
		return nil
	}
	keys := make([]string, 0, len(v))
	for k := range v {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]kv, 0, len(v))
	for _, k := range keys {
		for _, val := range v[k] {
			out = append(out, kv{k, val})
		}
	}
	return out
}

func userGet(u map[string]any, key, def string) string {
	if u == nil {
		return def
	}
	v, ok := u[key]
	if !ok {
		return def
	}
	if v == nil {
		return "None"
	}
	return formScalar(v)
}

func userField(u map[string]any, key string) string {
	return userGet(u, key, "")
}

// nz 在 v 为 0 时返回 def。
func nz(v, def int) int {
	if v == 0 {
		return def
	}
	return v
}

func secsOrNow(v int64) int64 {
	if v != 0 {
		return v
	}
	n, err := strconv.ParseInt(timestamp(10, 0), 10, 64)
	if err != nil {
		return 0
	}
	return n
}
