package app

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/hangone/WeBan/internal/assets"
	"github.com/hangone/WeBan/internal/config"
	"github.com/hangone/WeBan/internal/logx"
	"github.com/hangone/WeBan/internal/paths"
)

func TestCaptchaServiceTokenIsolation(t *testing.T) {
	if source := os.Getenv("WEBAN_TEST_CAPTCHA_SERVICE"); source != "" {
		probeLocalCaptcha(t, source)
		return
	}
	for _, source := range []string{"none", "config", "environment", "cli"} {
		t.Run(source, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestCaptchaServiceTokenIsolation$")
			cmd.Env = append(os.Environ(), "WEBAN_TEST_CAPTCHA_SERVICE="+source)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("local captcha service: %v\n%s", err, out)
			}
		})
	}
}

func probeLocalCaptcha(t *testing.T, source string) {
	t.Helper()
	cdp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"Browser":"test-browser"}`)
	}))
	defer cdp.Close()
	cdpURL, err := url.Parse(cdp.URL)
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	if err := ln.Close(); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WB_IMAGE_MODE", "all")
	t.Setenv("WB_PORT", strconv.Itoa(port))
	t.Setenv("WB_TOKEN", "account-login-token")
	t.Setenv("WB_CAPTCHA_URL", "")
	t.Setenv("WB_CAPTCHA_TOKEN", "")
	t.Setenv("WB_CDP_HOST", cdpURL.Hostname())
	t.Setenv("WB_CDP_PORT", cdpURL.Port())
	var cli config.CLI
	settings := map[string]any{}
	serviceToken := ""
	switch source {
	case "config":
		if err := os.Unsetenv("WB_CAPTCHA_TOKEN"); err != nil {
			t.Fatal(err)
		}
		settings["captcha_token"] = "config-service-token"
		serviceToken = "config-service-token"
	case "environment":
		settings["captcha_token"] = "config-service-token"
		t.Setenv("WB_CAPTCHA_TOKEN", "environment-service-token")
		serviceToken = "environment-service-token"
	case "cli":
		settings["captcha_token"] = "config-service-token"
		t.Setenv("WB_CAPTCHA_TOKEN", "environment-service-token")
		serviceToken = "cli-service-token"
		cli.CaptchaToken = &serviceToken
	}
	base, token, err := prepareCaptcha(cli, settings)
	if err != nil {
		t.Fatal(err)
	}
	if base != fmt.Sprintf("http://127.0.0.1:%d", port) {
		t.Fatalf("local service address = %s", base)
	}
	if token != serviceToken {
		t.Fatalf("captcha token = %q, want %q", token, serviceToken)
	}
	client := &http.Client{Timeout: time.Second}
	for _, path := range []string{"/captcha/text", "/captcha/exam", "/captcha/course"} {
		req, err := http.NewRequest(http.MethodPost, base+path, strings.NewReader(`{}`))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil || resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("%s: status=%d body=%s err=%v", path, resp.StatusCode, body, err)
		}
	}
	if token != "" {
		resp, err := client.Post(base+"/captcha/text", "application/json", strings.NewReader(`{}`))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("missing service token: status=%d", resp.StatusCode)
		}
	}
}

func TestPrepareCaptchaRejectsOccupiedService(t *testing.T) {
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"ok":true,"service":"another-service"}`)
	}))
	defer other.Close()
	_, _, err := prepareCaptcha(config.CLI{CaptchaURL: &other.URL}, map[string]any{})
	if err == nil || !strings.Contains(err.Error(), "已被其他程序占用") {
		t.Fatalf("occupied service: %v", err)
	}
}

func TestBundledTemplateOffline(t *testing.T) {
	root := filepath.Join("..", "..", "build", "repair-checks", "tmp")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp(root, "template-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	oldPath, oldCandidates := paths.ConfigPath, paths.ConfigExampleCandidates
	oldTemplate, oldURLs := assets.ConfigExample, config.ExampleURLs
	t.Cleanup(func() {
		paths.ConfigPath, paths.ConfigExampleCandidates = oldPath, oldCandidates
		assets.ConfigExample, config.ExampleURLs = oldTemplate, oldURLs
	})
	paths.ConfigPath = filepath.Join(dir, "config.toml")
	paths.ConfigExampleCandidates = nil
	assets.ConfigExample = "[settings]\nstudy_mode = \"force\"\n"
	config.ExampleURLs = nil
	got, err := loadAll(logx.System(), true, "test")
	if err != nil || got.Settings["study_mode"] != "force" {
		t.Fatalf("bundled template: settings=%v err=%v", got.Settings, err)
	}
	external := filepath.Join(dir, "external.toml")
	if err := os.WriteFile(external, []byte("[settings]\nstudy_mode = \"false\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(paths.ConfigPath); err != nil {
		t.Fatal(err)
	}
	paths.ConfigExampleCandidates = []string{external}
	got, err = loadAll(logx.System(), true, "test")
	if err != nil || got.Settings["study_mode"] != "false" {
		t.Fatalf("external template: settings=%v err=%v", got.Settings, err)
	}
}

func TestCaptchaEndpointURLPrecedence(t *testing.T) {
	for _, tc := range []struct {
		name, cli, env, configured, mode, port, want string
	}{
		{"default", "", "", "", "", "9123", "http://127.0.0.1:8765"},
		{"all port", "", "", "", "all", "9123", "http://127.0.0.1:9123"},
		{"all default", "", "", "", "all", "", "http://127.0.0.1:8765"},
		{"config", "", "", "https://config.example/", "all", "9123", "https://config.example"},
		{"environment", "", "https://env.example/", "https://config.example", "all", "9123", "https://env.example"},
		{"cli", "https://cli.example/", "https://env.example", "https://config.example", "all", "9123", "https://cli.example"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("WB_CAPTCHA_URL", tc.env)
			t.Setenv("WB_IMAGE_MODE", tc.mode)
			t.Setenv("WB_PORT", tc.port)
			cli := config.CLI{}
			if tc.cli != "" {
				cli.CaptchaURL = &tc.cli
			}
			got, _ := captchaEndpoint(cli, map[string]any{"captcha_url": tc.configured})
			if got != tc.want {
				t.Fatalf("captcha URL = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestPrepareCaptchaReusesExistingWebanService(t *testing.T) {
	existing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"ok":true,"service":"weban-server"}`)
	}))
	defer existing.Close()
	got, _, err := prepareCaptcha(config.CLI{CaptchaURL: &existing.URL}, map[string]any{})
	if err != nil || got != existing.URL {
		t.Fatalf("existing service: url=%s err=%v", got, err)
	}
}

func TestJupiterOnConfigurationValues(t *testing.T) {
	for _, tc := range []struct {
		value any
		want  bool
	}{
		{nil, false},
		{true, true},
		{false, false},
		{1, true},
		{0, false},
		{float64(1), false},
		{float32(1), true},
		{"1", true},
		{"TRUE", true},
		{"yes", true},
		{"1.0", false},
		{"false", false},
	} {
		if got := jupiterOn(tc.value); got != tc.want {
			t.Errorf("jupiterOn(%#v) = %t, want %t", tc.value, got, tc.want)
		}
	}
}
