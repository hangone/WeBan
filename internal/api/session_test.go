package api

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/hangone/WeBan/internal/errs"
)

func TestCheckHTTP(t *testing.T) {
	tests := []struct {
		name        string
		status      int
		body        []byte
		wantBlocked bool
		wantMessage string
	}{
		{name: "701 locked", status: 701, body: []byte(`{}`), wantBlocked: true, wantMessage: "系统检测到你的学习行为异常，账号将暂停学习1小时，账号锁定1小时后请按原方式重新进入平台"},
		{name: "403 multi login", status: 403, body: []byte(`{}`), wantBlocked: true, wantMessage: "系统检测到您的账号在多个设备上尝试同时登录，为了保障您的账号和数据安全，请勿在多台设备上同时登录，感谢您的理解和配合！"},
		{name: "401 login expired", status: 401, body: []byte(`{}`), wantBlocked: true, wantMessage: "登录已失效，请按原方式重新登录"},
		{name: "463 login expired", status: 463, body: []byte(`{}`), wantBlocked: true, wantMessage: "登录已失效，请按原方式重新登录"},
		{name: "html account locked", status: 200, body: []byte("\n  <html><body>Account locked</body></html>"), wantBlocked: true, wantMessage: "系统检测到你的学习行为异常，账号将暂停学习1小时，账号锁定1小时后请按原方式重新进入平台"},
		{name: "200 ok", status: 200, body: []byte(`{"code":0}`), wantBlocked: false},
		{name: "204 ok", status: 204, body: nil, wantBlocked: false},
		{name: "500 error", status: 500, body: []byte("internal error"), wantBlocked: false, wantMessage: "接口请求失败（HTTP 500），已停止当前账号"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := checkHTTP(tt.status, tt.body)
			if !tt.wantBlocked {
				if tt.wantMessage == "" {
					if err != nil {
						t.Fatalf("checkHTTP() error = %v, want nil", err)
					}
					return
				}
				if err == nil || err.Error() != tt.wantMessage {
					t.Fatalf("checkHTTP() error = %v, want %q", err, tt.wantMessage)
				}
				var blocked *errs.AccountBlocked
				if errors.As(err, &blocked) {
					t.Fatalf("checkHTTP() error type = %T, want generic error", err)
				}
				return
			}
			var blocked *errs.AccountBlocked
			if !errors.As(err, &blocked) {
				t.Fatalf("checkHTTP() error = %v (%T), want *errs.AccountBlocked", err, err)
			}
			if blocked.Message != tt.wantMessage {
				t.Fatalf("checkHTTP() message = %q, want %q", blocked.Message, tt.wantMessage)
			}
		})
	}
}

func TestDecodeJSONBody(t *testing.T) {
	t.Run("plain object", func(t *testing.T) {
		got, err := decodeJSONBody([]byte(`{"code":0,"msg":"ok"}`))
		if err != nil {
			t.Fatalf("decodeJSONBody() error = %v", err)
		}
		m, ok := got.(map[string]any)
		if !ok {
			t.Fatalf("decodeJSONBody() type = %T, want map[string]any", got)
		}
		if m["msg"] != "ok" || m["code"] != float64(0) {
			t.Fatalf("decodeJSONBody() = %#v", m)
		}
	})

	t.Run("wrapped json string", func(t *testing.T) {
		got, err := decodeJSONBody([]byte(`"{\"msg\":\"wrapped\",\"code\":1}"`))
		if err != nil {
			t.Fatalf("decodeJSONBody() error = %v", err)
		}
		m, ok := got.(map[string]any)
		if !ok {
			t.Fatalf("decodeJSONBody() type = %T, want map[string]any", got)
		}
		if m["msg"] != "wrapped" || m["code"] != float64(1) {
			t.Fatalf("decodeJSONBody() = %#v", m)
		}
	})

	t.Run("invalid json", func(t *testing.T) {
		if _, err := decodeJSONBody([]byte(`{"msg":`)); err == nil {
			t.Fatal("decodeJSONBody() error = nil, want error")
		}
	})
}

func TestDecodeFinish(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string
	}{
		{name: "jsonp", body: `callback({"msg":"ok"});`, want: "ok"},
		{name: "plain json", body: `{"msg":"plain"}`, want: "plain"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := decodeFinish(200, []byte(tt.body))
			if err != nil {
				t.Fatalf("decodeFinish() error = %v", err)
			}
			if got["msg"] != tt.want {
				t.Fatalf("decodeFinish() msg = %#v, want %q", got["msg"], tt.want)
			}
		})
	}
}

func TestWkzyFinishURL(t *testing.T) {
	const suffix = "/wxcourse/addJiaoXueJiHuainfo.action"
	tests := []struct {
		name    string
		rawURL  string
		wantURL string
	}{
		{name: "hndxzy", rawURL: "https://hndxzy.mycourse.cn/wxcourse/courseDetail.html", wantURL: "http://hndxre.mycourse.cn" + suffix},
		{name: "wxfreezy", rawURL: "https://wxfreezy.mycourse.cn/wxcourse/courseDetail.html", wantURL: "http://wxf.mycourse.cn/wxfree/addJiaoXueJiHuainfo.action"},
		{name: "aizy", rawURL: "https://aizy.mycourse.cn/wxcourse/courseDetail.html", wantURL: "http://aidsre.mycourse.cn" + suffix},
		{name: "mzy", rawURL: "https://mzy.mycourse.cn/wxcourse/courseDetail.html", wantURL: "http://mre.mycourse.cn" + suffix},
		{name: "czy", rawURL: "https://czy.mycourse.cn/wxcourse/courseDetail.html", wantURL: "http://community.mycourse.cn" + suffix},
		{name: "testzy", rawURL: "https://testzy.mycourse.cn/wxcourse/courseDetail.html", wantURL: "http://testcp.mycourse.cn" + suffix},
		{name: "default", rawURL: "https://cp.mycourse.cn/wxcourse/courseDetail.html", wantURL: "http://cp.mycourse.cn" + suffix},
		{name: "unknown domain", rawURL: "https://other.example/wxcourse/courseDetail.html", wantURL: "http://cp.mycourse.cn" + suffix},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := wkzyFinishURL(tt.rawURL); got != tt.wantURL {
				t.Fatalf("wkzyFinishURL(%q) = %q, want %q", tt.rawURL, got, tt.wantURL)
			}
		})
	}
}

func TestWkzyFinishParams(t *testing.T) {
	tests := []struct {
		name             string
		courseURL        string
		wantUserID       string
		wantJiaoXueJiHua string
		wantOK           bool
	}{
		{
			name:             "lowercase params",
			courseURL:        "https://hndxzy.mycourse.cn/wxcourse/courseDetail.html?userid=u-1&jiaoxuejihuaid=plan-1",
			wantUserID:       "u-1",
			wantJiaoXueJiHua: "plan-1",
			wantOK:           true,
		},
		{
			name:             "mixed case params with fragment",
			courseURL:        "https://hndxzy.mycourse.cn/wxcourse/courseDetail.html?UserID=u-2&JiaoXueJiHuaId=plan-2#/detail",
			wantUserID:       "u-2",
			wantJiaoXueJiHua: "plan-2",
			wantOK:           true,
		},
		{
			name:             "missing userid",
			courseURL:        "https://hndxzy.mycourse.cn/wxcourse/courseDetail.html?jiaoxuejihuaid=plan-3",
			wantJiaoXueJiHua: "plan-3",
			wantOK:           false,
		},
		{
			name:       "missing jiaoxuejihuaid",
			courseURL:  "https://hndxzy.mycourse.cn/wxcourse/courseDetail.html?userid=u-4",
			wantUserID: "u-4",
			wantOK:     false,
		},
		{
			name:      "missing both params",
			courseURL: "https://hndxzy.mycourse.cn/wxcourse/courseDetail.html",
			wantOK:    false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			userID, jiaoXueJiHua, ok := WkzyFinishParams(tt.courseURL)
			if userID != tt.wantUserID || jiaoXueJiHua != tt.wantJiaoXueJiHua || ok != tt.wantOK {
				t.Fatalf("WkzyFinishParams() = (%q, %q, %v), want (%q, %q, %v)", userID, jiaoXueJiHua, ok, tt.wantUserID, tt.wantJiaoXueJiHua, tt.wantOK)
			}
		})
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestFinishWkzyWithLocalTransport(t *testing.T) {
	var gotReq *http.Request
	api := &API{
		headers: make(http.Header),
		client: &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			gotReq = req
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/javascript"}},
				Body:       io.NopCloser(strings.NewReader(`callback({"msg":"ok"});`)),
				Request:    req,
			}, nil
		})},
	}
	courseURL := "https://hndxzy.mycourse.cn/wxcourse/courseDetail.html?UserID=u-9&JiaoXueJiHuaId=plan-9#/detail"
	got, err := api.FinishWkzy(courseURL)
	if err != nil {
		t.Fatalf("FinishWkzy() error = %v", err)
	}
	if gotReq == nil {
		t.Fatal("FinishWkzy() sent no request")
	}
	if gotReq.Method != http.MethodGet {
		t.Fatalf("method = %q, want GET", gotReq.Method)
	}
	if gotReq.URL.Scheme != "http" || gotReq.URL.Host != "hndxre.mycourse.cn" || gotReq.URL.Path != "/wxcourse/addJiaoXueJiHuainfo.action" {
		t.Fatalf("request URL = %s", gotReq.URL.String())
	}
	q := gotReq.URL.Query()
	if q.Get("userid") != "u-9" || q.Get("jiaoxuejihuaid") != "plan-9" {
		t.Fatalf("query params = %v", q)
	}
	if !strings.HasPrefix(q.Get("callback"), "jQuery1640") || q.Get("_") == "" {
		t.Fatalf("callback query = %q, _ = %q", q.Get("callback"), q.Get("_"))
	}
	if gotReq.Referer() != "https://hndxzy.mycourse.cn/wxcourse/courseDetail.html?UserID=u-9&JiaoXueJiHuaId=plan-9" {
		t.Fatalf("referer = %q", gotReq.Referer())
	}
	if got["msg"] != "ok" {
		t.Fatalf("FinishWkzy() result = %#v", got)
	}
}

func TestFinishWkzyMissingParams(t *testing.T) {
	called := false
	api := &API{
		headers: make(http.Header),
		client: &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			called = true
			return nil, errors.New("unexpected transport call")
		})},
	}
	_, err := api.FinishWkzy("https://hndxzy.mycourse.cn/wxcourse/courseDetail.html?userid=u-1")
	if err == nil || err.Error() != "wkzy 课程链接缺少 userid 或 jiaoxuejihuaid" {
		t.Fatalf("FinishWkzy() error = %v", err)
	}
	if called {
		t.Fatal("FinishWkzy() issued a request with missing params")
	}
}
