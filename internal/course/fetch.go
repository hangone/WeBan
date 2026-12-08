package course

import (
	"fmt"
	"net/url"
	"strings"
	"time"
	"unicode"

	"github.com/hangone/WeBan/internal/errs"
)

func CleanText(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if r == '_' || (r >= '一' && r <= '龥') || unicode.IsLetter(r) || unicode.IsNumber(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func SourceStr(q url.Values) string {
	if q.Get("weiban") != "weiban" {
		if q.Get("lyra") == "lyra" {
			return "LYRA"
		}
		return "PROTEUS"
	}
	if q.Get("source") == "moon" {
		return "MOON"
	}
	return "WEIBAN"
}

type Request struct {
	URL     string
	Header  map[string]string
	Drop    []string
	Timeout time.Duration
}

type Fetcher interface {
	Get(req Request) (status int, body []byte, err error)
}

func FetchText(f Fetcher, rawURL, referer string) (string, error) {
	header := map[string]string{}
	if referer != "" {
		header["Referer"] = referer
	}
	status, body, err := f.Get(Request{
		URL:     rawURL,
		Header:  header,
		Drop:    []string{"X-Token", "Origin", "Content-Type"},
		Timeout: 10 * time.Second,
	})
	if err != nil {
		return "", err
	}
	if status == 701 {
		return "", &errs.AccountBlocked{Message: "课程资源请求被限制，已停止当前账号"}
	}
	text := string(body)
	if status != 200 || strings.TrimSpace(text) == "" {
		return "", fmt.Errorf("课程资源读取失败（HTTP %d），跳过本门课程", status)
	}
	return text, nil
}
