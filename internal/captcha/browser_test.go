package captcha

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/gobwas/ws"
	"github.com/gobwas/ws/wsutil"
)

type browserTestCommand struct {
	ID        int64           `json:"id"`
	Method    string          `json:"method"`
	Params    json.RawMessage `json:"params"`
	SessionID string          `json:"sessionId"`
}

type browserTestCDP struct {
	server    *httptest.Server
	host      string
	port      int
	commands  chan browserTestCommand
	versions  chan string
	closed    chan struct{}
	onCommand func(*browserTestCDP, browserTestCommand) bool
	mu        sync.Mutex
	conn      net.Conn
}

func newBrowserTestCDP(t *testing.T, ipv6 bool, onCommand func(*browserTestCDP, browserTestCommand) bool) *browserTestCDP {
	t.Helper()
	network, address := "tcp4", "127.0.0.1:0"
	if ipv6 {
		network, address = "tcp6", "[::1]:0"
	}
	listener, err := net.Listen(network, address)
	if err != nil {
		if ipv6 {
			t.Skipf("IPv6 loopback unavailable: %v", err)
		}
		t.Fatal(err)
	}
	addr := listener.Addr().(*net.TCPAddr)
	c := &browserTestCDP{
		host: addr.IP.String(), port: addr.Port,
		commands: make(chan browserTestCommand, 256),
		versions: make(chan string, 16), closed: make(chan struct{}),
		onCommand: onCommand,
	}
	c.server = &httptest.Server{Listener: listener, Config: &http.Server{Handler: http.HandlerFunc(c.serveHTTP)}}
	c.server.Start()
	t.Cleanup(func() {
		c.mu.Lock()
		if c.conn != nil {
			_ = c.conn.Close()
		}
		c.mu.Unlock()
		c.server.Close()
	})
	return c
}

func (c *browserTestCDP) serveHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/json/version" {
		c.versions <- r.Host
		_ = json.NewEncoder(w).Encode(map[string]string{
			"Browser":              "test-browser",
			"webSocketDebuggerUrl": "ws://" + r.Host + "/devtools/browser/test",
		})
		return
	}
	if r.URL.Path != "/devtools/browser/test" {
		http.NotFound(w, r)
		return
	}
	conn, _, _, err := ws.UpgradeHTTP(r, w)
	if err != nil {
		return
	}
	c.mu.Lock()
	c.conn = conn
	c.mu.Unlock()
	defer conn.Close()
	defer close(c.closed)
	for {
		data, _, err := wsutil.ReadClientData(conn)
		if err != nil {
			return
		}
		var command browserTestCommand
		if json.Unmarshal(data, &command) != nil {
			return
		}
		c.commands <- command
		if c.onCommand != nil && c.onCommand(c, command) {
			continue
		}
		var result any = map[string]any{}
		switch command.Method {
		case "Target.createTarget":
			result = map[string]string{"targetId": "page"}
		case "Target.attachToTarget":
			result = map[string]string{"sessionId": "page-session"}
		case "Runtime.evaluate":
			var params struct{ Expression string }
			_ = json.Unmarshal(command.Params, &params)
			if params.Expression == "6 * 7" {
				result = map[string]any{"result": map[string]any{"type": "number", "value": 42}}
			} else {
				result = map[string]any{"result": map[string]string{"type": "object", "className": "Window", "objectId": "window"}}
			}
		case "Page.getFrameTree":
			result = map[string]any{"frameTree": map[string]any{"frame": map[string]string{
				"id": "page", "loaderId": "loader", "url": "about:blank",
				"securityOrigin": "://", "mimeType": "text/html",
			}}}
		case "Target.closeTarget":
			result = map[string]bool{"success": true}
		}
		if c.reply(command, result) != nil {
			return
		}
	}
}

func (c *browserTestCDP) write(message any) error {
	data, err := json.Marshal(message)
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return wsutil.WriteServerMessage(c.conn, ws.OpText, data)
}

func (c *browserTestCDP) reply(command browserTestCommand, result any) error {
	return c.write(map[string]any{"id": command.ID, "sessionId": command.SessionID, "result": result})
}

func (c *browserTestCDP) nextCommand(t *testing.T, method string) browserTestCommand {
	t.Helper()
	timer := time.NewTimer(time.Second)
	defer timer.Stop()
	for {
		select {
		case command := <-c.commands:
			if command.Method == method {
				return command
			}
		case <-timer.C:
			t.Fatalf("did not receive %s", method)
		}
	}
}

func browserTestAttach(t *testing.T, c *browserTestCDP) *session {
	t.Helper()
	startup, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	s, err := attachCDP(startup, c.host, c.port, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.close)
	return s
}

func browserTestWorkspace(t *testing.T) string {
	t.Helper()
	base, err := filepath.Abs(filepath.Join("..", "..", "build"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(base, 0o755); err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp(base, "captcha-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	for _, name := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(name, dir)
	}
	return dir
}

func TestCreateBrowserLimitedCancelsStalledCDP(t *testing.T) {
	t.Setenv("WB_BROWSER_START_TIMEOUT", "0.15")
	c := newBrowserTestCDP(t, false, func(_ *browserTestCDP, _ browserTestCommand) bool { return true })
	h := NewHandler("tenant", "user", "token", nil, "", c.host, c.port)
	done := make(chan error, 1)
	go func() {
		s, err := h.createBrowserLimited(true)
		if s != nil {
			s.close()
		}
		done <- err
	}()
	select {
	case err := <-done:
		if !errors.Is(err, errPageTimeout) {
			t.Fatalf("startup error = %v, want page timeout", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("CDP initialization did not stop at its startup deadline")
	}
	c.nextCommand(t, "Target.createTarget")
	select {
	case <-c.closed:
	case <-time.After(time.Second):
		t.Fatal("timed-out allocator left its websocket open")
	}
}

func TestCreateBrowserLimitedSessionSurvivesStartupCancel(t *testing.T) {
	t.Setenv("WB_BROWSER_START_TIMEOUT", "2")
	c := newBrowserTestCDP(t, false, nil)
	h := NewHandler("tenant", "user", "token", nil, "", c.host, c.port)
	s, err := h.createBrowserLimited(true)
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	var got int
	if err := s.run(time.Second, chromedp.Evaluate("6 * 7", &got)); err != nil {
		t.Fatalf("session stopped after startup cancellation: %v", err)
	}
	if got != 42 {
		t.Fatalf("evaluation = %d, want 42", got)
	}
}

func TestAttachCDPIPv6(t *testing.T) {
	c := newBrowserTestCDP(t, true, nil)
	startup, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	proc := &localProc{exited: make(chan struct{})}
	if err := waitCDP(startup, c.host, c.port, proc); err != nil {
		t.Fatalf("IPv6 readiness request: %v", err)
	}
	s := browserTestAttach(t, c)
	var got int
	if err := s.run(time.Second, chromedp.Evaluate("6 * 7", &got)); err != nil || got != 42 {
		t.Fatalf("IPv6 session evaluation = %d, %v", got, err)
	}
	endpoint := net.JoinHostPort(c.host, strconv.Itoa(c.port))
	for range 2 {
		select {
		case host := <-c.versions:
			if host != endpoint {
				t.Fatalf("CDP request authority = %q, want %q", host, endpoint)
			}
		case <-time.After(time.Second):
			t.Fatal("missing IPv6 CDP discovery request")
		}
	}
	if got, err := CheckBrowserHealth("", c.host, c.port); err != nil || got != endpoint {
		t.Fatalf("IPv6 health address = %q, %v", got, err)
	}
}

func TestAttachCDPCancellationCleansOwnedResources(t *testing.T) {
	dir := browserTestWorkspace(t)
	profile, err := os.MkdirTemp(dir, "profile-")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("WB_BROWSER_TEST_HELPER", "1")
	proc, err := startChrome(os.Args[0], []string{"-test.run=^TestBrowserProcessHelper$"})
	if err != nil {
		t.Fatal(err)
	}
	defer proc.kill()
	c := newBrowserTestCDP(t, false, func(_ *browserTestCDP, command browserTestCommand) bool {
		return command.Method == "Runtime.enable"
	})
	startup, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		s, err := attachCDP(startup, c.host, c.port, proc, profile)
		if s != nil {
			s.close()
		}
		done <- err
	}()
	select {
	case err := <-done:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("attach error = %v, want deadline exceeded", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("owned browser did not stop after CDP initialization timed out")
	}
	c.nextCommand(t, "Runtime.enable")
	if _, exited := proc.done(); !exited {
		t.Fatal("owned browser process survived failed initialization")
	}
	if _, err := os.Stat(profile); !os.IsNotExist(err) {
		t.Fatalf("browser profile survived failed initialization: %v", err)
	}
	select {
	case <-c.closed:
	case <-time.After(time.Second):
		t.Fatal("failed initialization left its allocator connected")
	}
}

func TestBrowserProcessHelper(t *testing.T) {
	if os.Getenv("WB_BROWSER_TEST_HELPER") != "1" {
		t.Skip("browser process helper")
	}
	time.Sleep(time.Minute)
}

func TestWaitCDPCancelsInflightRequest(t *testing.T) {
	canceled := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
		close(canceled)
	}))
	defer server.Close()
	addr := server.Listener.Addr().(*net.TCPAddr)
	startup, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	proc := &localProc{exited: make(chan struct{})}
	if err := waitCDP(startup, addr.IP.String(), addr.Port, proc); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("readiness error = %v, want deadline exceeded", err)
	}
	select {
	case <-canceled:
	case <-time.After(time.Second):
		t.Fatal("readiness HTTP request outlived startup cancellation")
	}
}
