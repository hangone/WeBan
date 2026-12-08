package client

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const defaultCaptchaURL = "http://127.0.0.1:8765"

type remoteCaptcha struct {
	base  string
	token string
	http  *http.Client
}

func newRemote(base, token string) *remoteCaptcha {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if base == "" {
		base = defaultCaptchaURL
	}
	return &remoteCaptcha{
		base:  base,
		token: strings.TrimSpace(token),
		http:  &http.Client{},
	}
}

func (r *remoteCaptcha) Text(image []byte) (string, error) {
	payload := map[string]string{
		"dataUrl": "data:image/png;base64," + base64.StdEncoding.EncodeToString(image),
	}
	var out struct {
		OK    bool   `json:"ok"`
		Code  string `json:"code"`
		Error string `json:"error"`
	}
	if err := r.post("/captcha/text", payload, 30*time.Second, &out); err != nil {
		return "", err
	}
	if !out.OK {
		if out.Error != "" {
			return "", fmt.Errorf("验证码服务识别失败: %s", out.Error)
		}
		return "", nil
	}
	return strings.TrimSpace(out.Code), nil
}

func (r *remoteCaptcha) Exam(userID, token, tenant string) (string, string, error) {
	return r.ticket("/captcha/exam", map[string]string{
		"userId":     userID,
		"token":      token,
		"tenantCode": tenant,
	}, 3*time.Minute)
}

func (r *remoteCaptcha) Course(userID, token, tenant string) (string, string, error) {
	return r.ticket("/captcha/course", map[string]string{
		"userId":     userID,
		"token":      token,
		"tenantCode": tenant,
	}, 6*time.Minute)
}

func (r *remoteCaptcha) ticket(path string, payload map[string]string, timeout time.Duration) (string, string, error) {
	if strings.TrimSpace(payload["userId"]) == "" || strings.TrimSpace(payload["token"]) == "" || strings.TrimSpace(payload["tenantCode"]) == "" {
		return "", "", fmt.Errorf("登录状态缺少 userId 或 token，无法向验证码服务出票")
	}
	var out struct {
		OK      bool   `json:"ok"`
		Randstr string `json:"randstr"`
		Ticket  string `json:"ticket"`
		Error   string `json:"error"`
	}
	if err := r.post(path, payload, timeout, &out); err != nil {
		return "", "", err
	}
	if !out.OK || out.Ticket == "" {
		msg := out.Error
		if msg == "" {
			msg = "验证码服务未返回 ticket"
		}
		return "", "", fmt.Errorf("%s", msg)
	}
	return out.Randstr, out.Ticket, nil
}

func (r *remoteCaptcha) post(path string, payload any, timeout time.Duration, dest any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodPost, r.base+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if r.token != "" {
		req.Header.Set("Authorization", "Bearer "+r.token)
	}
	client := *r.http
	client.Timeout = timeout
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("验证码服务不可达 %s: %s", r.base, err.Error())
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, dest); err != nil {
		return fmt.Errorf("验证码服务响应不是 JSON（HTTP %d）", resp.StatusCode)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var fail struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(raw, &fail)
		if fail.Error == "" {
			fail.Error = strings.TrimSpace(string(raw))
		}
		return fmt.Errorf("验证码服务 HTTP %d: %s", resp.StatusCode, fail.Error)
	}
	return nil
}
