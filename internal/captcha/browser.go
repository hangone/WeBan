package captcha

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/chromedp/chromedp"

	"github.com/hangone/WeBan/internal/term"
)

func IsNonInteractive() bool { return term.NonInteractive() }

const (
	errNoBrowserHealth = "未找到 Chrome / Chromium / Edge 浏览器。请通过以下方式之一提供：\n" +
		"  1. 在 config.toml 中配置 cdp_host 和 cdp_port 连接远程浏览器\n" +
		"  2. 在 config.toml 中配置 browser_path 指定浏览器路径\n" +
		"  3. 安装 Playwright: pip install playwright && playwright install chromium\n" +
		"  4. 安装 Chrome、Chromium 或 Edge"
	errNoBrowserLaunch = "未找到 Chrome / Chromium / Edge 浏览器。" +
		"请在 config.toml 中配置 browser_path，或安装最新版 Chrome / Chromium"
)

// DetectBrowser 按 Playwright 缓存、Windows 注册表、常见路径、PATH 查找浏览器。
func DetectBrowser() string {
	var candidates []string
	candidates = append(candidates, playwrightCandidates()...)
	candidates = append(candidates, registryCandidates()...)
	candidates = append(candidates, platformCandidates()...)
	for _, p := range candidates {
		if isFile(p) {
			return p
		}
	}
	for _, name := range []string{
		"google-chrome", "google-chrome-stable", "google-chrome-beta", "google-chrome-unstable",
		"chromium", "chromium-browser",
		"microsoft-edge-stable", "microsoft-edge-beta", "microsoft-edge-dev", "microsoft-edge",
		"chrome", "chrome.exe", "msedge", "msedge.exe",
	} {
		if found, err := exec.LookPath(name); err == nil && found != "" {
			return found
		}
	}
	return ""
}

func playwrightCandidates() []string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return nil
	}
	root := filepath.Join(home, ".cache", "ms-playwright")
	st, err := os.Stat(root)
	if err != nil || !st.IsDir() {
		return nil
	}
	var pattern string
	switch runtime.GOOS {
	case "linux":
		pattern = "chromium-*/chrome-linux/chrome"
	case "darwin":
		pattern = "chromium-*/chrome-mac/Chromium.app/Contents/MacOS/Chromium"
	case "windows":
		pattern = "chromium-*/chrome-win/chrome.exe"
	default:
		return nil
	}
	matches, err := filepath.Glob(filepath.Join(root, pattern))
	if err != nil || len(matches) == 0 {
		return nil
	}
	sort.Sort(sort.Reverse(sort.StringSlice(matches)))
	return matches
}

func platformCandidates() []string {
	switch runtime.GOOS {
	case "darwin":
		apps := "/Applications"
		names := []string{
			"Google Chrome", "Google Chrome Beta", "Google Chrome Dev", "Google Chrome Canary",
			"Chromium",
			"Microsoft Edge", "Microsoft Edge Beta", "Microsoft Edge Dev", "Microsoft Edge Canary",
		}
		out := make([]string, 0, len(names))
		for _, name := range names {
			out = append(out, fmt.Sprintf("%s/%s.app/Contents/MacOS/%s", apps, name, name))
		}
		return out
	case "linux":
		names := []string{
			"google-chrome", "google-chrome-stable", "google-chrome-beta", "google-chrome-unstable",
			"chromium", "chromium-browser",
			"microsoft-edge-stable", "microsoft-edge-beta", "microsoft-edge-dev", "microsoft-edge",
		}
		var out []string
		for _, name := range names {
			out = append(out, "/usr/bin/"+name, "/snap/bin/"+name)
		}
		out = append(out,
			"/opt/google/chrome/google-chrome",
			"/opt/google/chrome-beta/google-chrome",
			"/opt/google/chrome-unstable/google-chrome",
			"/opt/microsoft/msedge/msedge",
			"/opt/microsoft/msedge-beta/msedge",
			"/opt/microsoft/msedge-dev/msedge",
		)
		return out
	case "windows":
		local := os.Getenv("LOCALAPPDATA")
		pf64 := os.Getenv("PROGRAMW6432")
		pf := os.Getenv("PROGRAMFILES")
		pf86 := os.Getenv("PROGRAMFILES(X86)")
		return windowsBrowserCandidates(local, pf64, pf, pf86)
	default:
		return nil
	}
}

func windowsBrowserCandidates(local, pf64, pf, pf86 string) []string {
	bases := uniqueNonEmpty(local, pf64, pf, pf86)
	chrome := []string{"Google/Chrome", "Google/Chrome Beta", "Google/Chrome Dev", "Google/Chrome SxS"}
	chromium := []string{"Chromium"}
	edge := []string{"Microsoft/Edge", "Microsoft/Edge Beta", "Microsoft/Edge Dev", "Microsoft/Edge SxS"}
	var out []string
	for _, base := range bases {
		for _, name := range append(append([]string{}, chrome...), chromium...) {
			out = append(out, filepath.Join(base, filepath.FromSlash(name), "Application", "chrome.exe"))
		}
		for _, name := range edge {
			out = append(out, filepath.Join(base, filepath.FromSlash(name), "Application", "msedge.exe"))
		}
	}
	return out
}

func uniqueNonEmpty(items ...string) []string {
	seen := map[string]bool{}
	var out []string
	for _, it := range items {
		if it == "" || seen[it] {
			continue
		}
		seen[it] = true
		out = append(out, it)
	}
	return out
}

func isFile(path string) bool {
	st, err := os.Stat(path)
	return err == nil && !st.IsDir()
}

// CheckBrowserHealth 已给 CDP 地址时直接返回 host:port，否则拉起一次 headless 浏览器。
func CheckBrowserHealth(browserPath, cdpHost string, cdpPort int) (string, error) {
	if cdpHost != "" && cdpPort != 0 {
		return net.JoinHostPort(cdpHost, strconv.Itoa(cdpPort)), nil
	}
	resolved := ""
	if browserPath != "" && isFile(browserPath) {
		resolved = browserPath
	} else {
		resolved = DetectBrowser()
		if resolved == "" {
			return "", errors.New(errNoBrowserHealth)
		}
	}
	var last error
	for attempt := 1; attempt <= 2; attempt++ {
		err := probeBrowser(resolved)
		if err == nil {
			return resolved, nil
		}
		var miss *execMissingError
		if errors.As(err, &miss) {
			return "", fmt.Errorf("浏览器可执行文件不存在: %s", resolved)
		}
		last = err
		if attempt < 2 {
			time.Sleep(time.Second)
		}
	}
	return "", fmt.Errorf("浏览器启动失败: %v", last)
}

func probeBrowser(path string) error {
	startup, cancelStartup := context.WithTimeout(context.Background(), browserStartTimeout())
	defer cancelStartup()
	s, err := launchLocal(startup, path, true, nil)
	if err != nil {
		return err
	}
	defer s.close()
	ctx, cancel := context.WithTimeout(s.ctx, 15*time.Second)
	defer cancel()
	return chromedp.Run(ctx, chromedp.Navigate("data:text/html,<h1>ok</h1>"))
}

type execMissingError struct{ err error }

func (e *execMissingError) Error() string { return e.err.Error() }
func (e *execMissingError) Unwrap() error { return e.err }

func browserStartTimeout() time.Duration {
	v := strings.TrimSpace(os.Getenv("WB_BROWSER_START_TIMEOUT"))
	if v == "" {
		return 30 * time.Second
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil || f == 0 {
		return 30 * time.Second
	}
	return time.Duration(f * float64(time.Second))
}

type tailBuf struct {
	mu    sync.Mutex
	lines []string
}

func (t *tailBuf) add(s string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.lines = append(t.lines, s)
	if len(t.lines) > 40 {
		t.lines = t.lines[len(t.lines)-40:]
	}
}

func (t *tailBuf) tail() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(t.lines) == 0 {
		return ""
	}
	lines := t.lines
	if len(lines) > 10 {
		lines = lines[len(lines)-10:]
	}
	return "\n浏览器输出:\n" + strings.Join(lines, "\n")
}

type localProc struct {
	cmd      *exec.Cmd
	exited   chan struct{}
	exitCode int
	tail     tailBuf
}

func startChrome(path string, args []string) (*localProc, error) {
	cmd := exec.Command(path, args...)
	setProcAttr(cmd)
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		if isExecNotFound(err) {
			return nil, &execMissingError{err: err}
		}
		return nil, err
	}
	p := &localProc{cmd: cmd, exited: make(chan struct{}), exitCode: -1}
	go func() {
		r := bufio.NewReader(stderr)
		for {
			line, err := r.ReadString('\n')
			if line != "" {
				p.tail.add(strings.TrimRight(line, "\r\n"))
			}
			if err != nil {
				break
			}
		}
		_ = cmd.Wait()
		if cmd.ProcessState != nil {
			p.exitCode = cmd.ProcessState.ExitCode()
		}
		close(p.exited)
	}()
	return p, nil
}

func isExecNotFound(err error) bool {
	var ee *exec.Error
	if errors.As(err, &ee) {
		return errors.Is(ee.Err, exec.ErrNotFound) || os.IsNotExist(ee.Err)
	}
	return os.IsNotExist(err)
}

func (p *localProc) kill() {
	if p == nil || p.cmd == nil || p.cmd.Process == nil {
		return
	}
	select {
	case <-p.exited:
		return
	default:
	}
	signalStop(p.cmd.Process)
	select {
	case <-p.exited:
		return
	case <-time.After(5 * time.Second):
		signalKill(p.cmd.Process)
	}
	select {
	case <-p.exited:
	case <-time.After(5 * time.Second):
	}
}

func (p *localProc) done() (int, bool) {
	select {
	case <-p.exited:
		return p.exitCode, true
	default:
		return 0, false
	}
}

func freePort() (int, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	port := ln.Addr().(*net.TCPAddr).Port
	return port, ln.Close()
}

func chromeArgs(host string, port int, dataDir string, headless bool, extra []string) []string {
	args := []string{
		"--remote-allow-origins=*",
		"--no-first-run",
		"--no-service-autorun",
		"--no-default-browser-check",
		"--homepage=about:blank",
		"--no-pings",
		"--password-store=basic",
		"--disable-infobars",
		"--disable-breakpad",
		"--disable-dev-shm-usage",
		"--disable-session-crashed-bubble",
		"--disable-search-engine-choice-screen",
		"--user-data-dir=" + dataDir,
		"--disable-session-crashed-bubble",
		"--disable-features=IsolateOrigins,site-per-process",
	}
	for _, a := range extra {
		if !containsArg(args, a) {
			args = append(args, a)
		}
	}
	if headless {
		args = append(args, "--headless=new")
	}
	if isRoot() {
		args = append(args, "--no-sandbox")
	}
	args = append(args,
		"--remote-debugging-host="+host,
		"--remote-debugging-port="+strconv.Itoa(port),
	)
	return args
}

func containsArg(args []string, a string) bool {
	for _, x := range args {
		if x == a {
			return true
		}
	}
	return false
}

func handlerBrowserArgs() []string {
	return []string{
		"--window-size=428,818",
		"--mute-audio",
		"--disable-extensions",
		"--disable-default-apps",
		"--no-first-run",
		"--disable-infobars",
	}
}

func waitCDP(ctx context.Context, host string, port int, proc *localProc) error {
	endpoint := net.JoinHostPort(host, strconv.Itoa(port))
	client := &http.Client{Timeout: time.Second}
	for {
		if code, exited := proc.done(); exited {
			return fmt.Errorf("浏览器进程启动后退出（exit=%d）%s", code, proc.tail.tail())
		}
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("等待浏览器调试端口 %s 就绪: %w%s", endpoint, err, proc.tail.tail())
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+endpoint+"/json/version", nil)
		if err != nil {
			return err
		}
		resp, err := client.Do(req)
		if err == nil {
			body, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			if resp.StatusCode >= 200 && resp.StatusCode < 300 && bytes.Contains(body, []byte("webSocketDebuggerUrl")) {
				return nil
			}
		}
		timer := time.NewTimer(200 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
		case <-proc.exited:
			timer.Stop()
		case <-timer.C:
		}
	}
}

type session struct {
	ctx         context.Context
	cancel      context.CancelFunc
	allocCancel context.CancelFunc
	proc        *localProc
	dataDir     string
	owned       bool
	closed      bool
}

func launchLocal(startup context.Context, path string, headless bool, extra []string) (*session, error) {
	host := "127.0.0.1"
	port, err := freePort()
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "weban-browser-")
	if err != nil {
		return nil, err
	}
	proc, err := startChrome(path, chromeArgs(host, port, dir, headless, extra))
	if err != nil {
		os.RemoveAll(dir)
		return nil, err
	}
	if err := waitCDP(startup, host, port, proc); err != nil {
		proc.kill()
		os.RemoveAll(dir)
		return nil, err
	}
	return attachCDP(startup, host, port, proc, dir)
}

func attachCDP(startup context.Context, host string, port int, proc *localProc, dir string) (*session, error) {
	allocCtx, allocCancel := chromedp.NewRemoteAllocator(context.Background(), "http://"+net.JoinHostPort(host, strconv.Itoa(port)))
	ctx, cancel := chromedp.NewContext(allocCtx)
	s := &session{
		ctx: ctx, cancel: cancel, allocCancel: allocCancel,
		proc: proc, dataDir: dir, owned: proc != nil,
	}
	// 首次 Run 持有连接生命周期；启动期限只在初始化期间取消它。
	stop := context.AfterFunc(startup, allocCancel)
	err := chromedp.Run(ctx)
	if !stop() || startup.Err() != nil {
		err = startup.Err()
	}
	if err != nil {
		s.close()
		return nil, err
	}
	return s, nil
}

func (s *session) close() {
	if s == nil || s.closed {
		return
	}
	s.closed = true
	if s.cancel != nil {
		s.cancel()
	}
	if s.allocCancel != nil {
		s.allocCancel()
	}
	if s.owned {
		s.proc.kill()
	}
	if s.dataDir != "" {
		os.RemoveAll(s.dataDir)
	}
}

func (s *session) run(timeout time.Duration, actions ...chromedp.Action) error {
	if s == nil || s.ctx == nil {
		return errors.New("browser closed")
	}
	ctx := s.ctx
	if timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(s.ctx, timeout)
		defer cancel()
	}
	return chromedp.Run(ctx, actions...)
}
