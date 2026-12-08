package server

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/hangone/WeBan/internal/captcha"
	"github.com/hangone/WeBan/internal/logx"
)

const (
	maxImageBytes = 4 * 1024 * 1024
	imageTimeout  = 10 * time.Second
	pointUA       = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/148.0.0.0 Safari/537.36"
	pointReferer  = "https://turing.captcha.qcloud.com/"
	textUA        = "Mozilla/5.0 (WeBan server)"
)

var imageHosts = []string{
	"captcha.gtimg.com",
	"turing.captcha.qcloud.com",
	"turing.captcha.gtimg.com",
	"captcha.qcloud.com",
}

func hostAllowed(host string) bool {
	host = strings.ToLower(strings.TrimRight(host, "."))
	if host == "" {
		return false
	}
	for _, h := range imageHosts {
		if host == h || strings.HasSuffix(host, "."+h) {
			return true
		}
	}
	return false
}

func validateImageURL(raw string) (string, error) {
	if strings.TrimSpace(raw) == "" {
		return "", httpErr("缺少图片地址", 400)
	}
	if len(raw) > 2048 {
		return "", httpErr("图片地址过长", 400)
	}
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Scheme != "https" {
		return "", httpErr("图片地址必须是 https", 400)
	}
	host := strings.ToLower(parsed.Hostname())
	if host == "" {
		return "", httpErr("图片地址缺少主机名", 400)
	}
	if !hostAllowed(host) {
		return "", httpErr("图片域名不在白名单内: "+host, 400)
	}
	if err := resolvePublic(host); err != nil {
		return "", err
	}
	return strings.TrimSpace(raw), nil
}

func resolvePublic(host string) error {
	ips, err := net.LookupIP(strings.TrimRight(host, "."))
	if err != nil {
		return httpErr("域名解析失败: "+host, 400)
	}
	if len(ips) == 0 {
		return httpErr("域名解析为空: "+host, 400)
	}
	for _, ip := range ips {
		if ipBlocked(ip) {
			return httpErr("图片地址指向内网，已拒绝", 400)
		}
	}
	return nil
}

func httpClient() *http.Client {
	return &http.Client{
		Timeout: imageTimeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 30 {
				return fmt.Errorf("Exceeded 30 redirects.")
			}
			if _, err := validateImageURL(req.URL.String()); err != nil {
				return err
			}
			return nil
		},
	}
}

type xy struct {
	X int `json:"x"`
	Y int `json:"y"`
}

type pointResult struct {
	OK        bool `json:"ok"`
	Points    []xy `json:"points"`
	Missing   int  `json:"missing"`
	Width     int  `json:"width"`
	Height    int  `json:"height"`
	ElapsedMs int  `json:"elapsedMs"`
}

func solvePoint(bgURL, ansURL string) (pointResult, error) {
	started := time.Now()
	mainImg, err := fetchPointImage(bgURL)
	if err != nil {
		return pointResult{}, err
	}
	promptImg, err := fetchPointImage(ansURL)
	if err != nil {
		return pointResult{}, err
	}
	ordered, _, _ := captcha.DetectPoints(promptImg, mainImg)
	points := make([]xy, 0, len(ordered))
	missing := 0
	for _, item := range ordered {
		pt := xy{X: -1, Y: -1}
		if item != nil {
			pt = xy{X: item.X, Y: item.Y}
		}
		points = append(points, pt)
		if pt.X < 0 {
			missing++
		}
	}
	b := mainImg.Bounds()
	return pointResult{
		OK:        missing == 0,
		Points:    points,
		Missing:   missing,
		Width:     b.Dx(),
		Height:    b.Dy(),
		ElapsedMs: int(time.Since(started).Milliseconds()),
	}, nil
}

func fetchPointImage(raw string) (image.Image, error) {
	data, err := downloadImage(raw, pointUA, pointReferer, true)
	if err != nil {
		return nil, err
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, httpErr("图片无法解码", 422)
	}
	return img, nil
}

type textResult struct {
	Code      string `json:"code"`
	OK        bool   `json:"ok"`
	ElapsedMs int    `json:"elapsedMs"`
}

func solveText(imageURL, dataURL string) (textResult, error) {
	started := time.Now()
	var data []byte
	var err error
	if dataURL != "" {
		data, err = decodeDataURL(dataURL)
	} else {
		data, err = downloadImage(imageURL, textUA, "", false)
	}
	if err != nil {
		return textResult{}, err
	}
	if len(data) > maxImageBytes {
		return textResult{}, httpErr("图片过大", 413)
	}
	code := captcha.Recognize(data, logx.System())
	return textResult{
		Code:      code,
		OK:        code != "",
		ElapsedMs: int(time.Since(started).Milliseconds()),
	}, nil
}

func decodeDataURL(dataURL string) ([]byte, error) {
	const prefix = "data:image/"
	if !strings.HasPrefix(dataURL, prefix) {
		return nil, httpErr("dataUrl 必须是 data:image/ 开头", 400)
	}
	header, payload, ok := strings.Cut(dataURL, ",")
	if !ok || !strings.Contains(header, ";base64") {
		return nil, httpErr("dataUrl 必须是 base64 编码", 400)
	}
	if len(payload) > maxImageBytes*2 {
		return nil, httpErr("图片过大", 413)
	}
	out, err := base64.StdEncoding.Strict().DecodeString(payload)
	if err != nil {
		return nil, httpErr("dataUrl base64 解码失败", 400)
	}
	return out, nil
}

func downloadImage(raw, ua, referer string, checkDeclared bool) ([]byte, error) {
	clean, err := validateImageURL(raw)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequest(http.MethodGet, clean, nil)
	if err != nil {
		return nil, httpErr("下载图片失败: "+err.Error(), 400)
	}
	req.Header.Set("User-Agent", ua)
	if referer != "" {
		req.Header.Set("Referer", referer)
	}
	resp, err := httpClient().Do(req)
	if err != nil {
		if he, ok := unwrapHTTP(err); ok {
			return nil, he
		}
		return nil, httpErr("下载图片失败: "+err.Error(), 400)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, httpErr("下载图片失败: "+statusText(resp), 400)
	}
	if checkDeclared {
		if declared := resp.Header.Get("Content-Length"); declared != "" && digitsOnly(declared) {
			n, err := strconv.Atoi(declared)
			if err == nil && n > maxImageBytes {
				return nil, httpErr("图片过大", 413)
			}
		}
	}
	buf, err := readLimited(resp.Body, maxImageBytes)
	if err != nil {
		return nil, err
	}
	return buf, nil
}

func statusText(resp *http.Response) string {
	reason := strings.TrimSpace(strings.TrimPrefix(resp.Status, strconv.Itoa(resp.StatusCode)))
	kind := "Server Error"
	if resp.StatusCode < 500 {
		kind = "Client Error"
	}
	rawURL := ""
	if resp.Request != nil && resp.Request.URL != nil {
		rawURL = resp.Request.URL.String()
	}
	return fmt.Sprintf("%d %s: %s for url: %s", resp.StatusCode, kind, reason, rawURL)
}

func readLimited(r io.Reader, max int) ([]byte, error) {
	buf, err := io.ReadAll(io.LimitReader(r, int64(max)+1))
	if err != nil {
		return nil, httpErr("下载图片失败: "+err.Error(), 400)
	}
	if len(buf) > max {
		return nil, httpErr("图片过大", 413)
	}
	return buf, nil
}

func digitsOnly(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func unwrapHTTP(err error) (*statusError, bool) {
	var he *statusError
	if errors.As(err, &he) {
		return he, true
	}
	return nil, false
}
