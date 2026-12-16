package server

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/hangone/WeBan/internal/paths"
)

// LocalOptions 是进程内验证码服务的配置。
type LocalOptions struct {
	Host        string
	Port        int
	Token       string
	BrowserPath string
	CDPHost     string
	CDPPort     int
}

// StartLocal 在当前进程内启动验证码服务。端口上已有 weban 服务时直接复用。
func StartLocal(opts LocalOptions) (url string, started bool, err error) {
	host := strings.TrimSpace(opts.Host)
	if host == "" {
		host = "127.0.0.1"
	}
	port := opts.Port
	if port <= 0 {
		port = 8765
	}
	addr := net.JoinHostPort(host, strconv.Itoa(port))
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		base := "http://" + addr
		if exists, authorized := webanAt(base, strings.TrimSpace(opts.Token)); exists {
			if !authorized {
				return "", false, fmt.Errorf("验证码服务端口 %s 已被其他 WeBan 服务占用，但鉴权 Token 不一致", addr)
			}
			return base, false, nil
		}
		return "", false, fmt.Errorf("验证码服务端口 %s 已被其他程序占用: %v", addr, err)
	}
	browserPath, cdpHost, cdpPort, err := resolveBrowser(opts.BrowserPath, opts.CDPHost, opts.CDPPort)
	if err != nil {
		_ = ln.Close()
		return "", false, err
	}
	bank.setPath(paths.BundleAnswerPath)
	bank.load(true)
	cfg := serverConfig{Host: host, Port: port, Token: strings.TrimSpace(opts.Token)}
	srv := &http.Server{Handler: newHandler(cfg, browserPath, cdpHost, cdpPort)}
	go func() { _ = srv.Serve(ln) }()
	return "http://" + addr, true, nil
}

func webanAt(base, token string) (exists bool, authorized bool) {
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Get(base + "/health")
	if err != nil {
		return false, false
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return false, false
	}
	var body struct {
		Service string `json:"service"`
	}
	if json.NewDecoder(resp.Body).Decode(&body) != nil {
		return false, false
	}
	if body.Service != "weban-server" {
		return false, false
	}
	req, err := http.NewRequest(http.MethodGet, base+"/answer/stats", nil)
	if err != nil {
		return true, false
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	statsResp, err := client.Do(req)
	if err != nil {
		return true, false
	}
	defer statsResp.Body.Close()
	return true, statsResp.StatusCode == http.StatusOK
}
