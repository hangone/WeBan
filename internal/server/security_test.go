package server

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/hangone/WeBan/internal/paths"
)

func TestAuthBeforeRateLimit(t *testing.T) {
	h := newHandler(serverConfig{Host: "127.0.0.1", Port: 8765, Token: "secret", Rate: 1}, "", "", 0)
	do := func(token string) int {
		req := httptest.NewRequest(http.MethodPost, "/answer/match", strings.NewReader(`{}`))
		req.RemoteAddr = "192.0.2.10:1234"
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	if code := do("wrong"); code != http.StatusUnauthorized {
		t.Fatalf("bad token status = %d, want 401", code)
	}
	if code := do("secret"); code != http.StatusBadRequest {
		t.Fatalf("valid token status = %d, want 400", code)
	}
	if code := do("secret"); code != http.StatusTooManyRequests {
		t.Fatalf("second valid request status = %d, want 429", code)
	}
}

func TestAnswerStatsRequiresTokenAndHidesPath(t *testing.T) {
	oldPath := paths.BundleAnswerPath
	paths.BundleAnswerPath = "/private/secret/dir/answer.json"
	t.Cleanup(func() { paths.BundleAnswerPath = oldPath })
	h := newHandler(serverConfig{Host: "127.0.0.1", Port: 8765, Token: "secret"}, "", "", 0)

	req := httptest.NewRequest(http.MethodGet, "/answer/stats", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated stats status = %d, want 401", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/answer/stats", nil)
	req.Header.Set("Authorization", "Bearer secret")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("authenticated stats status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	if strings.Contains(body, "/private/secret") || !strings.Contains(body, `"file":"answer.json"`) {
		t.Fatalf("stats body leaks path or misses basename: %s", body)
	}
}

func TestAnswerMatchAcceptsLargeBatch(t *testing.T) {
	items := make([]map[string]any, 80)
	for i := range items {
		items[i] = map[string]any{
			"id":    i,
			"title": strings.Repeat("题目内容", 40) + string(rune('A'+i%26)),
			"optionList": []any{
				map[string]any{"content": strings.Repeat("选项内容", 30)},
			},
		}
	}
	body := map[string]any{"items": items}
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) <= maxBodyBytes {
		t.Fatalf("test payload too small: %d bytes", len(raw))
	}
	h := newHandler(serverConfig{Host: "127.0.0.1", Port: 8765}, "", "", 0)
	req := httptest.NewRequest(http.MethodPost, "/answer/match", bytes.NewReader(raw))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("large match batch status = %d, body=%s", rec.Code, rec.Body.String())
	}
}

func TestCaptchaTextAcceptsFourMiBImage(t *testing.T) {
	image := make([]byte, 2200*1024)
	dataURL := "data:image/png;base64," + base64.StdEncoding.EncodeToString(image)
	payload, err := json.Marshal(map[string]any{"dataUrl": dataURL})
	if err != nil {
		t.Fatal(err)
	}
	if len(payload) <= 2<<20 {
		t.Fatalf("test payload too small: %d bytes", len(payload))
	}
	h := newHandler(serverConfig{Host: "127.0.0.1", Port: 8765}, "", "", 0)
	req := httptest.NewRequest(http.MethodPost, "/captcha/text", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code == http.StatusRequestEntityTooLarge {
		t.Fatalf("captcha text rejected valid-size body: %s", rec.Body.String())
	}
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("captcha text status = %d, body=%s", rec.Code, rec.Body.String())
	}
}

func TestLimiterPrunesExpiredKeys(t *testing.T) {
	l := &limiter{perMin: 2}
	l.hits = map[string][]time.Time{
		"old": {time.Now().Add(-2 * time.Minute)},
	}
	if !l.allow("new") {
		t.Fatal("first request rejected")
	}
	l.mu.Lock()
	_, stillThere := l.hits["old"]
	l.mu.Unlock()
	if stillThere {
		t.Fatal("expired limiter key retained")
	}
}
