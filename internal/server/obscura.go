package server

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"
)

const obscuraPort = "9222"

func StartObscura() error {
	bin := strings.TrimSpace(os.Getenv("WB_OBSCURA_BIN"))
	if bin == "" {
		bin = "/obscura"
	}
	if st, err := os.Stat(bin); err != nil || st.IsDir() {
		return fmt.Errorf("验证码浏览器不存在: %s", bin)
	}
	cmd := exec.Command(bin, "serve", "--host", "127.0.0.1", "--port", obscuraPort)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("无法启动 obscura: %v", err)
	}
	if err := waitURL("http://127.0.0.1:"+obscuraPort+"/json/version", 15*time.Second); err != nil {
		_ = cmd.Process.Kill()
		return fmt.Errorf("obscura 端口 %s 在 15 秒内没有就绪", obscuraPort)
	}
	return nil
}

func waitURL(url string, timeout time.Duration) error {
	client := &http.Client{Timeout: time.Second}
	deadline := time.Now().Add(timeout)
	for {
		resp, err := client.Get(url)
		if err == nil {
			_, _ = io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			if resp.StatusCode >= 200 && resp.StatusCode < 300 {
				return nil
			}
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("timeout")
		}
		time.Sleep(100 * time.Millisecond)
	}
}
