package app

import (
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"time"

	"github.com/hangone/WeBan/internal/logx"
	"github.com/hangone/WeBan/internal/version"
)

const (
	githubRepo         = "hangone/WeBan"
	updateCheckTimeout = 3 * time.Second
)

var releaseTag = regexp.MustCompile(`/releases/tag/([^/?#]+)`)

func checkUpdateAsync(ver string) {
	go checkUpdate(ver)
}

func checkUpdate(ver string) {
	log := logx.System()
	tag, page, ok := fetchLatest(log, ver)
	if !ok {
		log.Warning("检查更新失败（GitHub 及镜像均不可用），已跳过")
		return
	}
	if version.Less(ver, tag) {
		log.Warningf("发现新版本 %s（当前 %s），请前往 %s 下载更新", tag, ver, page)
		return
	}
	log.Infof("已是最新版本（%s）", ver)
}

func fetchLatest(log *logx.Logger, ver string) (tag, page string, ok bool) {
	api := "https://api.github.com/repos/" + githubRepo + "/releases/latest"
	client := &http.Client{Timeout: updateCheckTimeout}
	for _, src := range []struct{ name, url string }{
		{"GitHub", api},
		{"gh-proxy.com", "https://gh-proxy.com/" + api},
	} {
		req, err := http.NewRequest(http.MethodGet, src.url, nil)
		if err != nil {
			log.Debugf("更新检查：%s 失败（%s）", src.name, err)
			continue
		}
		req.Header.Set("Accept", "application/vnd.github+json")
		req.Header.Set("User-Agent", "WeBan/"+ver)
		resp, err := client.Do(req)
		if err != nil {
			log.Debugf("更新检查：%s 失败（%s）", src.name, err)
			continue
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			log.Debugf("更新检查：%s 返回 HTTP %d", src.name, resp.StatusCode)
			continue
		}
		var data map[string]any
		if err := json.Unmarshal(body, &data); err != nil {
			log.Debugf("更新检查：%s 响应解析失败（%s）", src.name, err)
			continue
		}
		raw, _ := data["tag_name"].(string)
		if raw == "" {
			log.Debugf("更新检查：%s 响应缺少 tag_name", src.name)
			continue
		}
		html, _ := data["html_url"].(string)
		if html == "" {
			html = "https://github.com/" + githubRepo + "/releases/tag/" + raw
		}
		return raw, html, true
	}

	pageURL := "https://ghfast.top/https://github.com/" + githubRepo + "/releases/latest"
	fast := &http.Client{
		Timeout: updateCheckTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	req, err := http.NewRequest(http.MethodGet, pageURL, nil)
	if err != nil {
		log.Debugf("更新检查：ghfast.top 失败（%s）", err)
		return "", "", false
	}
	req.Header.Set("User-Agent", "WeBan/"+ver)
	resp, err := fast.Do(req)
	if err != nil {
		log.Debugf("更新检查：ghfast.top 失败（%s）", err)
		return "", "", false
	}
	resp.Body.Close()
	loc := resp.Header.Get("Location")
	if m := releaseTag.FindStringSubmatch(loc); len(m) == 2 {
		tag = m[1]
		return tag, "https://github.com/" + githubRepo + "/releases/tag/" + tag, true
	}
	log.Debugf("更新检查：ghfast.top 返回 HTTP %d，未跳转到标签页", resp.StatusCode)
	return "", "", false
}
