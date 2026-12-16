package captcha

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"math"
	"math/rand"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/fetch"
	"github.com/chromedp/cdproto/input"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"

	"github.com/hangone/WeBan/internal/logx"
)

const (
	tcaptchaSDKURL     = "https://turing.captcha.qcloud.com/TJCaptcha.js"
	examCaptchaAppID   = "190330343"
	courseCaptchaAppID = "195119536"
	examEntryURL       = "https://weiban.mycourse.cn/#/course"
	courseEntryURL     = "https://mcwk.mycourse.cn/"
	captchaUA          = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/148.0.0.0 Safari/537.36"
	captchaReferer     = "https://turing.captcha.qcloud.com/"
	pollInterval       = 100 * time.Millisecond
	pointerPause       = 120 * time.Millisecond
	clickPause         = 180 * time.Millisecond
	// 实测成功回调在 1.1 秒内返回。超时只缩短点错之后的等待。
	resultWait = 3 * time.Second
)

const showJS = `
    (() => {
      window.__captchaResult = null;
      try {
        const captcha = new TencentCaptcha(__APP_ID__, function(res){
            window.__captchaResult = res;
        }, { userLanguage: 'zh-cn' });
        captcha.show();
        window.__captcha = captcha;
      } catch(e) { window.__captchaResult = 'ERROR: ' + String(e); }
    })();
`

const queryJS = `
    (() => {
      const bg = document.querySelector('.tencent-captcha-dy__verify-bg-img');
      const ans = document.querySelector('.tencent-captcha-dy__header-answer img');
      const btn = document.querySelector('.tencent-captcha-dy__verify-confirm-btn');
      const refresh = document.querySelector('.tencent-captcha-dy__footer-icon--refresh');
      function rectOf(el){ if(!el) return null; const r=el.getBoundingClientRect();
        return {x:r.x,y:r.y,w:r.width,h:r.height}; }
      const bgStyle = bg ? window.getComputedStyle(bg).backgroundImage : '';
      let bgUrl = '';
      const m = bgStyle.match(/url\(["']?(.+?)["']?\)/);
      if (m) bgUrl = m[1];
      return {
        bgUrl: bgUrl,
        bgRect: rectOf(bg),
        ansUrl: ans ? ans.src : '',
        ansRect: rectOf(ans),
        btnRect: rectOf(btn),
        btnCls: btn ? btn.className : '',
        refreshRect: rectOf(refresh),
        result: window.__captchaResult,
      };
    })();
`

var errPageTimeout = errors.New("page timeout")

// Handler 通过浏览器处理腾讯验证码。
type Handler struct {
	tenantCode   string
	userID       string
	token        string
	log          *logx.Logger
	browserPath  string
	cdpHost      string
	cdpPort      int
	headlessOnly bool
}

func NewHandler(tenantCode, userID, token string, log *logx.Logger, browserPath, cdpHost string, cdpPort int) *Handler {
	return &Handler{
		tenantCode:  tenantCode,
		userID:      userID,
		token:       token,
		log:         log,
		browserPath: browserPath,
		cdpHost:     cdpHost,
		cdpPort:     cdpPort,
	}
}

// SetHeadlessOnly 关闭可见浏览器回退。验证码服务没有操作员盯着窗口。
func (h *Handler) SetHeadlessOnly() {
	if h != nil {
		h.headlessOnly = true
	}
}

func (h *Handler) info(msg string) {
	if h != nil && h.log != nil {
		h.log.Info(msg)
	}
}

func (h *Handler) infof(f string, a ...any) {
	if h != nil && h.log != nil {
		h.log.Infof(f, a...)
	}
}

func (h *Handler) warning(msg string) {
	if h != nil && h.log != nil {
		h.log.Warning(msg)
	}
}

func (h *Handler) warningf(f string, a ...any) {
	if h != nil && h.log != nil {
		h.log.Warningf(f, a...)
	}
}

func (h *Handler) success(msg string) {
	if h != nil && h.log != nil {
		h.log.Success(msg)
	}
}

func (h *Handler) HandleExam(userExamPlanID string) (randstr, ticket string, err error) {
	_ = userExamPlanID
	h.info("正在处理无感验证码")
	sess, err := h.buildPage(examEntryURL, true)
	if err != nil {
		return "", "", err
	}
	defer h.quit(sess, "无感验证码")
	randstr, ticket, err = h.runCaptcha(sess, examCaptchaAppID, 120*time.Second)
	if err != nil {
		return "", "", err
	}
	h.success("已获取无感验证码")
	return randstr, ticket, nil
}

func (h *Handler) HandleCourse() (randstr, ticket string, err error) {
	rounds, err := envInt("WB_CAPTCHA_ROUNDS", 2)
	if err != nil {
		return "", "", err
	}
	attempts, err := envInt("WB_CAPTCHA_ATTEMPTS", 3)
	if err != nil {
		return "", "", err
	}
	h.info("正在自动识别验证码...")
	var last error
	for round := 1; round <= rounds; round++ {
		if round > 1 {
			h.warningf("自动识别未完成，重建无头浏览器重试（第 %d/%d 轮）", round, rounds)
			time.Sleep(time.Second)
		}
		sess, err := h.buildPage(courseEntryURL, true)
		if err != nil {
			last = err
			h.warningf("自动识别浏览器启动失败（第 %d/%d 轮）: %v", round, rounds, err)
			continue
		}
		res, err := h.autoSolve(sess, courseCaptchaAppID, attempts)
		if err != nil {
			last = err
			h.quit(sess, "自动识别")
			h.warningf("自动识别异常（第 %d/%d 轮）: %v", round, rounds, err)
			continue
		}
		if res.found {
			h.success("验证码自动识别成功")
			h.quit(sess, "自动识别")
			return res.randstr, res.ticket, nil
		}
		h.quit(sess, "自动识别")
	}
	if last != nil {
		h.warningf("自动识别曾发生异常，将回退到手动: %v", last)
	}
	time.Sleep(time.Second)
	if h.headlessOnly || IsNonInteractive() {
		return "", "", errors.New("验证码自动识别连续失败且处于无交互模式，无法手动完成验证，已跳过该课程")
	}
	h.info(strings.Repeat("=", 50))
	h.warning("自动识别失败，请手动完成验证码！")
	h.info("请在浏览器窗口中完成图片点选验证，完成后程序将自动继续")
	h.info(strings.Repeat("=", 50))
	sess, err := h.buildPage(courseEntryURL, false)
	if err != nil {
		return "", "", err
	}
	defer h.quit(sess, "手动验证")
	randstr, ticket, err = h.runCaptcha(sess, courseCaptchaAppID, 120*time.Second)
	if err != nil {
		return "", "", err
	}
	h.success("验证码手动验证完成")
	return randstr, ticket, nil
}

func (h *Handler) quit(s *session, label string) {
	if s == nil {
		return
	}
	defer func() {
		if rec := recover(); rec != nil && label != "" {
			h.warningf("关闭浏览器异常 (%s): %v", label, rec)
		}
	}()
	s.close()
	if label != "" {
		h.infof("已关闭浏览器 (%s)", label)
	}
}

func (h *Handler) createBrowserLimited(headless bool) (*session, error) {
	startup, cancel := context.WithTimeout(context.Background(), browserStartTimeout())
	defer cancel()
	s, err := h.createBrowser(startup, headless)
	if startup.Err() != nil {
		if s != nil {
			s.close()
		}
		return nil, errPageTimeout
	}
	return s, err
}

func (h *Handler) createBrowser(startup context.Context, headless bool) (*session, error) {
	if h.cdpHost != "" && h.cdpPort != 0 {
		s, err := attachCDP(startup, h.cdpHost, h.cdpPort, nil, "")
		if err != nil {
			return nil, fmt.Errorf("无法连接 CDP 浏览器 (%s)。请检查：\n  1. 远程浏览器是否已启动并开放调试端口\n  2. config.toml 中 cdp_host 和 cdp_port 是否正确: %w", net.JoinHostPort(h.cdpHost, strconv.Itoa(h.cdpPort)), err)
		}
		return s, nil
	}
	path := h.browserPath
	if path == "" {
		path = DetectBrowser()
	}
	if path == "" {
		return nil, errors.New(errNoBrowserLaunch)
	}
	var last error
	for attempt := 1; attempt <= 2; attempt++ {
		s, err := launchLocal(startup, path, headless, handlerBrowserArgs())
		if err == nil {
			return s, nil
		}
		if startup.Err() != nil {
			return nil, startup.Err()
		}
		last = err
		if attempt < 2 {
			select {
			case <-startup.Done():
				return nil, startup.Err()
			case <-time.After(time.Second):
			}
		}
	}
	return nil, fmt.Errorf("无法启动浏览器 (%s): %v\n  1. 在 config.toml 中配置 browser_path 指定浏览器路径\n  2. 在 config.toml 中配置 cdp_host 和 cdp_port 连接远程浏览器\n  3. 安装最新版 Chrome 或 Chromium", path, last)
}

func (h *Handler) buildPage(entry string, headless bool) (*session, error) {
	h.info("正在打开验证码入口页面")
	sess, err := h.createBrowserLimited(headless)
	if err != nil {
		if errors.Is(err, errPageTimeout) {
			return nil, errors.New("页面加载超时，请检查网络连接")
		}
		return nil, err
	}
	if err := h.preparePage(sess, entry); err != nil {
		if errors.Is(err, errPageTimeout) {
			h.quit(sess, "页面构建超时")
			return nil, errors.New("页面加载超时，请检查网络连接")
		}
		h.quit(sess, "页面构建")
		return nil, err
	}
	return sess, nil
}

func (h *Handler) preparePage(s *session, entry string) error {
	if entry != courseEntryURL && entry != examEntryURL {
		return errors.New("验证码入口必须使用官方固定地址")
	}
	if err := s.restrictNavigation(entry); err != nil {
		return err
	}
	if err := s.run(30*time.Second, chromedp.Navigate(entry)); err != nil {
		return navErr(err)
	}
	js := "const user = " + authJSON(h.userID, h.token, h.tenantCode) + ";\nlocalStorage.setItem('user', JSON.stringify(user));"
	if err := s.run(15*time.Second, chromedp.Evaluate(js, nil)); err != nil {
		return err
	}
	if err := h.ensureSDK(s); err != nil {
		return err
	}
	h.info("页面准备完成")
	return nil
}

func (s *session) restrictNavigation(entry string) error {
	var mainFrame cdp.FrameID
	if err := s.run(15*time.Second, chromedp.ActionFunc(func(ctx context.Context) error {
		tree, err := page.GetFrameTree().Do(ctx)
		if err == nil {
			mainFrame = tree.Frame.ID
		}
		return err
	})); err != nil {
		return err
	}
	origin, _ := url.Parse(entry)
	chromedp.ListenTarget(s.ctx, func(event any) {
		paused, ok := event.(*fetch.EventRequestPaused)
		if !ok {
			return
		}
		go func() {
			var action chromedp.Action = fetch.ContinueRequest(paused.RequestID)
			if paused.FrameID == mainFrame && !trustedCaptchaNavigation(paused.Request.URL, origin.Hostname()) {
				action = fetch.FailRequest(paused.RequestID, network.ErrorReasonBlockedByClient)
			}
			if err := s.run(5*time.Second, action); err != nil {
				s.cancel()
			}
		}()
	})
	return s.run(15*time.Second, fetch.Enable().WithPatterns([]*fetch.RequestPattern{{
		ResourceType: network.ResourceTypeDocument,
		RequestStage: fetch.RequestStageRequest,
	}}))
}

func trustedCaptchaNavigation(rawURL, host string) bool {
	u, err := url.Parse(rawURL)
	return err == nil && u.Scheme == "https" && u.User == nil &&
		strings.EqualFold(u.Hostname(), host) && (u.Port() == "" || u.Port() == "443")
}

func navErr(err error) error {
	if errors.Is(err, context.DeadlineExceeded) {
		return errPageTimeout
	}
	return err
}

func (h *Handler) ensureSDK(s *session) error {
	js := fmt.Sprintf(`if (typeof TencentCaptcha === 'undefined') {
                const script = document.createElement('script');
                script.src = '%s';
                script.async = false;
                document.head.appendChild(script);
            }`, tcaptchaSDKURL)
	if err := s.run(15*time.Second, chromedp.Evaluate(js, nil)); err != nil {
		return err
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		var loaded bool
		if err := s.run(5*time.Second, chromedp.Evaluate("(() => typeof TencentCaptcha !== 'undefined')()", &loaded)); err != nil {
			return err
		}
		if loaded {
			return nil
		}
		if time.Now().After(deadline) {
			h.warning("腾讯验证码 SDK 加载超时")
			return errors.New("腾讯验证码 SDK 加载超时")
		}
		time.Sleep(pollInterval)
	}
}

func (h *Handler) runCaptcha(s *session, appID string, timeout time.Duration) (string, string, error) {
	if err := h.trigger(s, appID); err != nil {
		return "", "", err
	}
	return h.waitCaptcha(s, timeout)
}

func (h *Handler) trigger(s *session, appID string) error {
	js := strings.Replace(showJS, "__APP_ID__", quoteJSON(appID), 1)
	return s.run(15*time.Second, chromedp.Evaluate(js, nil))
}

func (h *Handler) waitCaptcha(s *session, timeout time.Duration) (string, string, error) {
	deadline := time.Now().Add(timeout)
	expr := "(() => window.__captchaResult)()"
	for time.Now().Before(deadline) {
		raw, err := s.evalRaw(5*time.Second, expr)
		if err != nil {
			return "", "", err
		}
		if len(raw) == 0 || string(raw) == "null" {
			time.Sleep(pollInterval)
			continue
		}
		var text string
		if json.Unmarshal(raw, &text) == nil {
			if strings.HasPrefix(text, "ERROR:") {
				return "", "", fmt.Errorf("验证码初始化失败: %s", strings.TrimSpace(strings.TrimPrefix(text, "ERROR:")))
			}
			time.Sleep(pollInterval)
			continue
		}
		var m map[string]any
		if json.Unmarshal(raw, &m) != nil {
			time.Sleep(pollInterval)
			continue
		}
		ticket, ticketOK := stringVal(m["ticket"])
		ret, retOK := asFloat(m["ret"])
		if retOK && ret == 0 && ticketOK && ticket != "" {
			randstr, _ := stringVal(m["randstr"])
			return randstr, ticket, nil
		}
		return "", "", fmt.Errorf("验证码未通过: ret=%s", formatValue(m["ret"]))
	}
	return "", "", errors.New("等待验证码回调超时")
}

type solveOut struct {
	randstr, ticket string
	found           bool
}

func (h *Handler) autoSolve(s *session, appID string, maxRetry int) (solveOut, error) {
	var zero solveOut
	for attempt := 1; attempt <= maxRetry; attempt++ {
		if err := s.run(5*time.Second, chromedp.Evaluate("window.__captchaResult = null;", nil)); err != nil {
			return zero, err
		}
		if attempt == 1 {
			if err := h.trigger(s, appID); err != nil {
				return zero, err
			}
		} else if err := h.clickRefresh(s); err != nil {
			return zero, err
		}
		out, err := h.autoSolveOnce(s, attempt)
		if err != nil {
			return zero, err
		}
		if out.found {
			return out, nil
		}
	}
	return zero, nil
}

func (h *Handler) autoSolveOnce(s *session, attempt int) (solveOut, error) {
	var zero solveOut
	h.infof("自动识别: 第 %d 次尝试", attempt)
	readyAt := time.Now()
	st, err := waitState(12*time.Second, pollInterval, func() (*captchaState, bool, error) {
		return h.maybeState(s)
	})
	if err != nil {
		return zero, err
	}
	if st == nil {
		h.warning("自动识别: 验证码图片未就绪")
		return zero, nil
	}
	mainImg, promptImg, err := fetchCaptchaPair(st.BgURL, st.AnsURL)
	if err != nil {
		h.warningf("自动识别: 抓图失败 - %v", err)
		return zero, nil
	}
	natW := mainImg.Bounds().Dx()
	natH := mainImg.Bounds().Dy()
	if natW == 0 || natH == 0 || st.BgRect == nil {
		h.warning("自动识别: 验证码图片未就绪")
		return zero, nil
	}
	fetched := time.Since(readyAt)
	detectedAt := time.Now()
	ordered, _, base := DetectPoints(promptImg, mainImg)
	h.infof("自动识别: 取图 %dms，识别 %dms，代价 %.2f/%.2f/%.2f", fetched.Milliseconds(), time.Since(detectedAt).Milliseconds(), base[0], base[1], base[2])
	dumpCaptcha(os.Getenv("WB_CAPTCHA_DUMP"), promptImg, mainImg, ordered, base)
	if ordered[0] == nil || ordered[1] == nil || ordered[2] == nil {
		h.warningf("自动识别: 识别有缺失 %s", formatPoints(ordered))
		return zero, nil
	}
	scaleX := st.BgRect.W / float64(natW)
	scaleY := st.BgRect.H / float64(natH)
	for idx, p := range ordered {
		vx := int(math.Trunc(st.BgRect.X + float64(p.X)*scaleX))
		vy := int(math.Trunc(st.BgRect.Y + float64(p.Y)*scaleY))
		cx := vx + rand.Intn(7) - 3
		cy := vy + rand.Intn(7) - 3
		if err := mouseMove(s, cx, cy); err != nil {
			return zero, err
		}
		time.Sleep(pointerPause)
		if err := mouseClick(s, cx, cy); err != nil {
			return zero, err
		}
		h.infof("自动识别: 点击 #%d at (%d, %d)", idx+1, cx, cy)
		time.Sleep(clickPause)
	}
	_, err = waitState(3*time.Second, pollInterval, func() (*captchaState, bool, error) {
		cur, err := s.queryState()
		if err != nil || cur == nil {
			return nil, false, err
		}
		if strings.Contains(cur.BtnCls, "--disabled") {
			return nil, false, nil
		}
		return cur, true, nil
	})
	if err != nil {
		return zero, err
	}
	final, err := s.queryState()
	if err != nil {
		return zero, err
	}
	btn := st.BtnRect
	if final != nil && final.BtnRect != nil {
		btn = final.BtnRect
	}
	if btn == nil {
		h.warning("自动识别: 找不到提交按钮")
		return zero, nil
	}
	bx := int(math.Trunc(btn.X + btn.W/2))
	by := int(math.Trunc(btn.Y + btn.H/2))
	if err := mouseMove(s, bx, by); err != nil {
		return zero, err
	}
	time.Sleep(pointerPause)
	if err := mouseClick(s, bx, by); err != nil {
		return zero, err
	}
	randstr, ticket, err := h.waitCaptcha(s, resultWait)
	if err != nil {
		if isCaptchaResultErr(err) {
			h.warningf("自动识别: %v", err)
			return zero, nil
		}
		return zero, err
	}
	return solveOut{randstr: randstr, ticket: ticket, found: true}, nil
}

func dumpCaptcha(dir string, prompt, main image.Image, ordered [3]*image.Point, base [3]float64) {
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	name := time.Now().Format("150405.000")
	writePNG(filepath.Join(dir, name+"-prompt.png"), prompt)
	writePNG(filepath.Join(dir, name+"-main.png"), main)
	text := fmt.Sprintf("base %.0f %.0f %.0f\n%s\n", base[0], base[1], base[2], formatPoints(ordered))
	_ = os.WriteFile(filepath.Join(dir, name+".txt"), []byte(text), 0o644)
}

func writePNG(path string, img image.Image) {
	f, err := os.Create(path)
	if err != nil {
		return
	}
	defer f.Close()
	_ = png.Encode(f, img)
}

func (h *Handler) maybeState(s *session) (*captchaState, bool, error) {
	st, err := s.queryState()
	if err != nil || st == nil {
		return nil, false, err
	}
	if !strings.HasPrefix(st.BgURL, "http") || !strings.HasPrefix(st.AnsURL, "http") {
		return nil, false, nil
	}
	if st.BgRect == nil || st.BgRect.X < 0 || st.BgRect.Y < 0 {
		return nil, false, nil
	}
	return st, true, nil
}

func (h *Handler) clickRefresh(s *session) error {
	st, err := s.queryState()
	if err != nil || st == nil || st.RefreshRect == nil {
		return err
	}
	oldURL := st.BgURL
	rx := int(math.Trunc(st.RefreshRect.X + st.RefreshRect.W/2))
	ry := int(math.Trunc(st.RefreshRect.Y + st.RefreshRect.H/2))
	if err := mouseMove(s, rx, ry); err != nil {
		return err
	}
	time.Sleep(pointerPause)
	if err := mouseClick(s, rx, ry); err != nil {
		return err
	}
	_, err = waitState(3*time.Second, pollInterval, func() (*captchaState, bool, error) {
		cur, qerr := s.queryState()
		if qerr != nil || cur == nil || cur.BgURL == "" || cur.BgURL == oldURL {
			return nil, false, qerr
		}
		return cur, true, nil
	})
	return err
}

type cssRect struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
	H float64 `json:"h"`
}

type captchaState struct {
	BgURL       string   `json:"bgUrl"`
	BgRect      *cssRect `json:"bgRect"`
	AnsURL      string   `json:"ansUrl"`
	BtnRect     *cssRect `json:"btnRect"`
	BtnCls      string   `json:"btnCls"`
	RefreshRect *cssRect `json:"refreshRect"`
}

func (s *session) queryState() (*captchaState, error) {
	var st captchaState
	err := s.run(5*time.Second, chromedp.Evaluate(queryJS, &st))
	if err != nil {
		if errors.Is(err, chromedp.ErrJSNull) || errors.Is(err, chromedp.ErrJSUndefined) {
			return nil, nil
		}
		return nil, err
	}
	return &st, nil
}

func (s *session) evalRaw(timeout time.Duration, expr string) (json.RawMessage, error) {
	var raw json.RawMessage
	err := s.run(timeout, chromedp.Evaluate(expr, &raw))
	if err != nil {
		if errors.Is(err, chromedp.ErrJSNull) || errors.Is(err, chromedp.ErrJSUndefined) {
			return json.RawMessage("null"), nil
		}
		return nil, err
	}
	return raw, nil
}

func waitState(timeout, interval time.Duration, pred func() (*captchaState, bool, error)) (*captchaState, error) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		st, ok, err := pred()
		if err != nil || ok {
			return st, err
		}
		time.Sleep(interval)
	}
	st, ok, err := pred()
	if err != nil || ok {
		return st, err
	}
	return nil, nil
}

func mouseMove(s *session, x, y int) error {
	return s.run(5*time.Second, chromedp.MouseEvent(input.MouseMoved, float64(x), float64(y)))
}

func mouseClick(s *session, x, y int) error {
	return s.run(5*time.Second, chromedp.MouseClickXY(float64(x), float64(y)))
}

func isCaptchaResultErr(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return msg == "等待验证码回调超时" || strings.HasPrefix(msg, "验证码未通过:")
}

func fetchCaptchaPair(bgURL, ansURL string) (image.Image, image.Image, error) {
	type got struct {
		img image.Image
		err error
	}
	bgCh := make(chan got, 1)
	ansCh := make(chan got, 1)
	go func() {
		img, err := fetchCaptchaImage(bgURL)
		bgCh <- got{img, err}
	}()
	go func() {
		img, err := fetchCaptchaImage(ansURL)
		ansCh <- got{img, err}
	}()
	bg := <-bgCh
	ans := <-ansCh
	if bg.err != nil {
		return nil, nil, bg.err
	}
	if ans.err != nil {
		return nil, nil, ans.err
	}
	return bg.img, ans.img, nil
}

func fetchCaptchaImage(url string) (image.Image, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", captchaUA)
	req.Header.Set("Referer", captchaReferer)
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		kind := "Client"
		if resp.StatusCode >= 500 {
			kind = "Server"
		}
		return nil, fmt.Errorf("%d %s Error: %s for url: %s", resp.StatusCode, kind, http.StatusText(resp.StatusCode), url)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	img, _, err := image.Decode(bytes.NewReader(body))
	if err != nil || img == nil {
		n := len(url)
		if n > 120 {
			n = 120
		}
		return nil, fmt.Errorf("无法解码图片: %s", url[:n])
	}
	return img, nil
}

func envInt(name string, def int) (int, error) {
	v, ok := os.LookupEnv(name)
	if !ok {
		return def, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, fmt.Errorf("invalid literal for int() with base 10: '%s'", v)
	}
	return n, nil
}

func quoteJSON(v any) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return `""`
	}
	return strings.TrimRight(buf.String(), "\n")
}

func authJSON(userID, token, tenant string) string {
	return "{" + quoteJSON("userId") + ": " + quoteJSON(userID) + ", " + quoteJSON("token") + ": " + quoteJSON(token) + ", " + quoteJSON("tenantCode") + ": " + quoteJSON(tenant) + "}"
}

func stringVal(v any) (string, bool) {
	s, ok := v.(string)
	return s, ok
}

func asFloat(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case json.Number:
		f, err := x.Float64()
		return f, err == nil
	default:
		return 0, false
	}
}

func formatValue(v any) string {
	switch x := v.(type) {
	case nil:
		return "None"
	case float64:
		if math.IsNaN(x) {
			return "nan"
		}
		if math.IsInf(x, 1) {
			return "inf"
		}
		if math.IsInf(x, -1) {
			return "-inf"
		}
		if x == math.Trunc(x) && x >= math.MinInt64 && x <= math.MaxInt64 {
			return strconv.FormatInt(int64(x), 10)
		}
		return strconv.FormatFloat(x, 'g', -1, 64)
	case string:
		return x
	case bool:
		if x {
			return "True"
		}
		return "False"
	default:
		return fmt.Sprint(x)
	}
}
