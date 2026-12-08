package server

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/hangone/WeBan/internal/captcha"
	"github.com/hangone/WeBan/internal/logx"
)

type ticketResult struct {
	OK        bool   `json:"ok"`
	Randstr   string `json:"randstr"`
	Ticket    string `json:"ticket"`
	ElapsedMs int    `json:"elapsedMs"`
}

// resolveBrowser 合并显式参数、环境变量与自动检测。
func resolveBrowser(browserPath, cdpHost string, cdpPort int) (path, host string, port int, err error) {
	path = strings.TrimSpace(browserPath)
	if path == "" {
		path = strings.TrimSpace(os.Getenv("WB_BROWSER_PATH"))
	}
	host = strings.TrimSpace(cdpHost)
	if host == "" {
		host = strings.TrimSpace(os.Getenv("WB_CDP_HOST"))
	}
	portText := ""
	if cdpPort != 0 {
		portText = strconv.Itoa(cdpPort)
	} else {
		portText = strings.TrimSpace(os.Getenv("WB_CDP_PORT"))
	}
	switch {
	case host != "" && portText != "":
		port, err = strconv.Atoi(portText)
		if err != nil || port <= 0 {
			return "", "", 0, fmt.Errorf("WB_CDP_PORT 不是端口: %s", portText)
		}
		if !cdpAlive(host, port) {
			return "", "", 0, fmt.Errorf("无法连接 CDP 浏览器 (%s)", net.JoinHostPort(host, strconv.Itoa(port)))
		}
		return "", host, port, nil
	case host != "" || portText != "":
		return "", "", 0, fmt.Errorf("WB_CDP_HOST 与 WB_CDP_PORT 需要同时设置")
	}
	if cdpAlive("127.0.0.1", 9222) {
		return "", "127.0.0.1", 9222, nil
	}
	if path != "" {
		if st, statErr := os.Stat(path); statErr != nil || st.IsDir() {
			return "", "", 0, fmt.Errorf("浏览器可执行文件不存在: %s", path)
		}
		return path, "", 0, nil
	}
	path = captcha.DetectBrowser()
	if path == "" {
		return "", "", 0, fmt.Errorf("验证码服务未找到浏览器。在这台机器安装 Chrome / Chromium / Edge，或设置 WB_CDP_HOST 与 WB_CDP_PORT 连接已启动的浏览器")
	}
	return path, "", 0, nil
}

func cdpAlive(host string, port int) bool {
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Get("http://" + net.JoinHostPort(host, strconv.Itoa(port)) + "/json/version")
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil || resp.StatusCode < 200 || resp.StatusCode >= 400 {
		return false
	}
	var data map[string]any
	if json.Unmarshal(body, &data) != nil {
		return false
	}
	_, ok := data["Browser"]
	return ok
}

func (h *handler) solveExam(body map[string]any) (int, any, error) {
	return h.solveTicket(body, false)
}

func (h *handler) solveCourse(body map[string]any) (int, any, error) {
	return h.solveTicket(body, true)
}

func (h *handler) solveTicket(body map[string]any, course bool) (int, any, error) {
	userID := jsonString(body["userId"])
	token := jsonString(body["token"])
	tenant := jsonString(body["tenantCode"])
	if userID == "" || token == "" || tenant == "" {
		return 0, nil, httpErr("缺少 userId、token 或 tenantCode", 400)
	}
	started := time.Now()
	worker := captcha.NewHandler(tenant, userID, token, logx.System(), h.browserPath, h.cdpHost, h.cdpPort)
	worker.SetHeadlessOnly()
	var randstr, ticket string
	var err error
	if course {
		randstr, ticket, err = worker.HandleCourse()
	} else {
		randstr, ticket, err = worker.HandleExam(userID)
	}
	if err != nil {
		return 0, nil, httpErr(err.Error(), 502)
	}
	return 200, ticketResult{
		OK:        true,
		Randstr:   randstr,
		Ticket:    ticket,
		ElapsedMs: int(time.Since(started).Milliseconds()),
	}, nil
}

func jsonString(v any) string {
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t)
	case json.Number:
		return t.String()
	default:
		return ""
	}
}
