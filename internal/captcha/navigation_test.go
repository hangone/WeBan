package captcha

import (
	"encoding/json"
	"sync/atomic"
	"testing"
)

func browserTestPause(c *browserTestCDP, requestID, rawURL, frameID, redirectedFrom string) error {
	return c.write(map[string]any{
		"method": "Fetch.requestPaused", "sessionId": "page-session",
		"params": map[string]any{
			"requestId": requestID, "frameId": frameID, "resourceType": "Document",
			"redirectedRequestId": redirectedFrom,
			"request": map[string]any{
				"url": rawURL, "method": "GET", "headers": map[string]string{},
				"initialPriority": "High", "referrerPolicy": "no-referrer",
			},
		},
	})
}

func TestPreparePageRejectsArbitraryEntries(t *testing.T) {
	var navigated atomic.Bool
	c := newBrowserTestCDP(t, false, func(c *browserTestCDP, command browserTestCommand) bool {
		if command.Method != "Page.navigate" {
			return false
		}
		navigated.Store(true)
		_ = c.reply(command, map[string]string{"frameId": "page", "errorText": "test navigation"})
		return true
	})
	s := browserTestAttach(t, c)
	h := NewHandler("tenant", "user", "token", nil, "", c.host, c.port)
	for _, entry := range []string{
		"http://127.0.0.1/private", "https://[::1]/private", "https://10.0.0.1/private",
		"https://example.invalid/redirect", "http://mcwk.mycourse.cn/",
		"https://mcwk.mycourse.cn@127.0.0.1/", "https://user@mcwk.mycourse.cn/",
		"https://mcwk.mycourse.cn/arbitrary-course", "file:///private/file",
	} {
		if err := h.preparePage(s, entry); err == nil {
			t.Errorf("accepted arbitrary captcha entry %q", entry)
		}
	}
	if navigated.Load() {
		t.Fatal("an arbitrary captcha entry reached browser navigation")
	}
}

func TestCaptchaNavigationBlocksRedirectsBeforeCredentials(t *testing.T) {
	for _, destination := range []string{
		"http://127.0.0.1/private", "https://[::1]/private", "https://localhost/private",
		"https://10.0.0.1/private", "https://169.254.169.254/private",
		"https://example.invalid/", "https://mcwk.mycourse.cn.evil.invalid/",
		"http://mcwk.mycourse.cn/", "https://mcwk.mycourse.cn:8443/",
		"https://mcwk.mycourse.cn@127.0.0.1/", "https://user@mcwk.mycourse.cn/",
	} {
		t.Run(destination, func(t *testing.T) {
			var navigation browserTestCommand
			fetchEnabled := false
			var forwarded, credentialsEvaluated atomic.Bool
			c := newBrowserTestCDP(t, false, func(c *browserTestCDP, command browserTestCommand) bool {
				switch command.Method {
				case "Fetch.enable":
					var params struct {
						Patterns []struct{ ResourceType, RequestStage string }
					}
					_ = json.Unmarshal(command.Params, &params)
					fetchEnabled = len(params.Patterns) == 0
					for _, pattern := range params.Patterns {
						if (pattern.ResourceType == "" || pattern.ResourceType == "Document") &&
							(pattern.RequestStage == "" || pattern.RequestStage == "Request") {
							fetchEnabled = true
						}
					}
				case "Runtime.evaluate":
					var params struct{ Expression string }
					_ = json.Unmarshal(command.Params, &params)
					if params.Expression != "self" {
						credentialsEvaluated.Store(true)
					}
				case "Page.navigate":
					navigation = command
					if fetchEnabled {
						_ = browserTestPause(c, "initial", courseEntryURL, "page", "")
					} else {
						forwarded.Store(true)
						_ = c.reply(command, map[string]string{"frameId": "page", "errorText": "unrestricted navigation"})
					}
					return true
				case "Fetch.continueRequest":
					var params struct{ RequestID string }
					_ = json.Unmarshal(command.Params, &params)
					_ = c.reply(command, map[string]any{})
					if params.RequestID == "initial" {
						_ = browserTestPause(c, "redirect", destination, "page", "initial")
					} else {
						forwarded.Store(true)
						_ = c.reply(navigation, map[string]string{"frameId": "page", "errorText": "redirect escaped"})
					}
					return true
				case "Fetch.failRequest":
					_ = c.reply(command, map[string]any{})
					_ = c.reply(navigation, map[string]string{"frameId": "page", "errorText": "net::ERR_BLOCKED_BY_CLIENT"})
					return true
				}
				return false
			})
			s := browserTestAttach(t, c)
			h := NewHandler("tenant", "user", "token", nil, "", c.host, c.port)
			if err := h.preparePage(s, courseEntryURL); err == nil {
				t.Fatal("redirect to an untrusted origin succeeded")
			}
			if forwarded.Load() {
				t.Fatal("redirect destination was allowed to reach the network")
			}
			if credentialsEvaluated.Load() {
				t.Fatal("credentials were evaluated after a rejected redirect")
			}
		})
	}
}

func TestCaptchaNavigationAllowsOfficialOriginAndCaptchaFrame(t *testing.T) {
	c := newBrowserTestCDP(t, false, nil)
	s := browserTestAttach(t, c)
	if err := s.restrictNavigation(courseEntryURL); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct{ url, frame string }{
		{"https://mcwk.mycourse.cn/", "page"},
		{"https://mcwk.mycourse.cn:443/redirected", "page"},
		{"https://MCWK.MYCOURSE.CN/redirected", "page"},
		{"https://turing.captcha.qcloud.com/cap_union_new_show", "captcha-frame"},
	} {
		if err := browserTestPause(c, "request", test.url, test.frame, "initial"); err != nil {
			t.Fatal(err)
		}
		command := c.nextCommand(t, "Fetch.continueRequest")
		var params struct{ RequestID string }
		if err := json.Unmarshal(command.Params, &params); err != nil || params.RequestID != "request" {
			t.Fatalf("allowed navigation was not resumed: %s, %v", command.Params, err)
		}
	}
}
