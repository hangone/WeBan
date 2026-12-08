package app

import (
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"github.com/hangone/WeBan/internal/assets"
	"github.com/hangone/WeBan/internal/client"
	"github.com/hangone/WeBan/internal/config"
	"github.com/hangone/WeBan/internal/logx"
	"github.com/hangone/WeBan/internal/paths"
	"github.com/hangone/WeBan/internal/server"
	"github.com/hangone/WeBan/internal/term"
	"github.com/hangone/WeBan/internal/version"
)

func Main() {
	cli, err := config.Parse(os.Args[1:])
	if err != nil {
		var status *config.StatusError
		if errors.As(err, &status) {
			os.Exit(status.Code)
		}
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	applyDataDir(cli)
	nonInteractive := cli.NonInteractive || term.NonInteractive()
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt)
	go func() {
		<-sig
		fmt.Println("用户终止")
		if !nonInteractive && !term.Active() {
			_, _ = term.Ask("按回车键退出")
		}
		os.Exit(0)
	}()
	defer func() {
		if r := recover(); r != nil {
			fmt.Fprintf(os.Stderr, "运行失败: %v\n%s", r, debug.Stack())
		}
		if !nonInteractive {
			_, _ = term.Ask("按回车键退出")
		}
	}()
	if err := paths.Init(); err != nil {
		fmt.Fprintf(os.Stderr, "运行失败: %s\n%s", err, debug.Stack())
		return
	}
	applyConfigPath(cli)
	runTS := time.Now().Format("20060102-150405")
	if err := logx.Init(paths.LogsDir, runTS); err != nil {
		fmt.Fprintf(os.Stderr, "运行失败: %s\n%s", err, debug.Stack())
		return
	}
	if err := run(cli, nonInteractive, runTS); err != nil {
		logx.System().Errorf("运行失败: %s", err.Error())
		fmt.Fprintf(os.Stderr, "%s", debug.Stack())
	}
}

func applyDataDir(cli config.CLI) {
	raw := ""
	if cli.DataDir != nil && strings.TrimSpace(*cli.DataDir) != "" {
		raw = *cli.DataDir
	} else if v := strings.TrimSpace(os.Getenv("WB_DATA_DIR")); v != "" {
		raw = v
	} else {
		return
	}
	abs, err := filepath.Abs(raw)
	if err != nil {
		abs = raw
	}
	_ = os.Setenv("WB_DATA_DIR", abs)
}

func applyConfigPath(cli config.CLI) {
	raw := ""
	if cli.Config != nil && *cli.Config != "" {
		raw = *cli.Config
	} else if v := strings.TrimSpace(os.Getenv("WB_CONFIG")); v != "" {
		raw = v
	}
	if raw == "" {
		return
	}
	abs, err := filepath.Abs(raw)
	if err != nil {
		abs = raw
	}
	paths.ConfigPath = abs
}

func run(cli config.CLI, nonInteractive bool, runTS string) error {
	log := logx.System()
	ver := version.String()
	log.Infof("程序启动，当前版本：%s", ver)
	if paths.UsedFallback {
		log.Warningf("程序目录不可写，配置、题库和日志改存：%s", paths.AppDir)
	}
	checkUpdateAsync(ver)
	log.Info("程序更新地址：https://github.com/hangone/WeBan")

	file, err := loadAll(log, nonInteractive, ver)
	if err != nil {
		return err
	}
	settings := file.Settings
	ai := config.MergeAI(file.AI, cli)
	accounts := file.Account
	capURL, capToken, err := prepareCaptcha(cli, settings)
	if err != nil {
		return err
	}
	cliAcc := cliAccount(cli)
	if cliAcc != nil {
		tenant := config.AsText(cliAcc["tenant_name"])
		accounts = insertCLI(accounts, cliAcc, tenant)
		who := config.AsText(cliAcc["username"])
		if who == "" {
			who = config.AsText(cliAcc["user_id"])
		}
		log.Infof("使用命令行/环境变量指定账号：%s/%s", tenant, who)
	}
	valid := filterValid(accounts)
	if len(valid) == 0 {
		if nonInteractive {
			msg := fmt.Sprintf("没有找到有效的账号配置，请检查 %s", paths.ConfigPath)
			if cliAcc == nil {
				msg += " 或设置 WB_TENANT_NAME/WB_USERNAME/WB_PASSWORD"
			}
			log.Error(msg)
			os.Exit(1)
		}
		log.Warning("未找到有效账号，请按提示输入账号信息")
		for {
			account, ok := promptAccount(log)
			if !ok {
				log.Error("输入被中断，退出")
				os.Exit(1)
			}
			user := config.AsText(account["username"])
			plog := log.With(user)
			plog.Infof("正在验证账号 %s/%s ...", account["tenant_name"], user)
			c, err := client.New(client.Options{
				TenantName:   config.AsText(account["tenant_name"]),
				Account:      user,
				Password:     config.AsText(account["password"]),
				Log:          plog,
				CaptchaURL:   capURL,
				CaptchaToken: capToken,
				Debug:        cli.Debug || config.Truthy(os.Getenv("WB_DEBUG")),
			})
			if err != nil {
				return err
			}
			got, err := c.Login()
			if err != nil {
				return err
			}
			if got != nil {
				if err := saveAccount(log, account); err != nil {
					return err
				}
				file, err = loadAll(log, nonInteractive, ver)
				if err != nil {
					return err
				}
				settings = file.Settings
				ai = config.MergeAI(file.AI, cli)
				accounts = file.Account
				break
			}
			plog.Error("登录失败：学校全称或用户名/密码不正确，请重新输入")
		}
		valid = filterValid(accounts)
	}
	if len(valid) == 1 && !nonInteractive {
		name := accountLabel(valid[0])
		choice, err := term.Ask(fmt.Sprintf("当前账号：%s，是否更换账号？(y/N，默认N): ", name))
		if err != nil {
			return err
		}
		if strings.EqualFold(strings.TrimSpace(choice), "y") {
			if err := openEditor(log, paths.ConfigPath); err != nil {
				return err
			}
			file, err = loadAll(log, nonInteractive, ver)
			if err != nil {
				return err
			}
			settings = file.Settings
			ai = config.MergeAI(file.AI, cli)
			valid = filterValid(file.Account)
			if len(valid) == 0 {
				log.Error("没有有效的账号配置")
				os.Exit(1)
			}
		}
	}
	accounts = valid
	log.Infof("共加载到 %d 个账号", len(accounts))

	capURL, capToken, err = prepareCaptcha(cli, settings)
	if err != nil {
		return err
	}
	settings["captcha_url"] = capURL
	settings["captcha_token"] = capToken
	log.Infof("验证码服务：%s", capURL)
	workers, err := workerCount(cli, settings, len(accounts))
	if err != nil {
		return err
	}
	parallel := len(accounts) > 1
	if len(accounts) > 1 && !nonInteractive {
		choice, err := term.Ask(fmt.Sprintf("检测到 %d 个账号，是否同时运行？(Y/n，默认Y): ", len(accounts)))
		if err != nil {
			return err
		}
		parallel = !strings.EqualFold(strings.TrimSpace(choice), "n")
	}
	return runAccounts(cli, accounts, settings, ai, nonInteractive, runTS, workers, parallel)
}

func loadAll(log *logx.Logger, nonInteractive bool, ver string) (config.File, error) {
	_, err := os.Stat(paths.ConfigPath)
	if err != nil {
		if !os.IsNotExist(err) {
			return config.File{}, err
		}
		if !nonInteractive {
			log.Infof("未找到配置文件（%s），接下来按提示输入学校、学号、密码即可", paths.ConfigPath)
			return emptyFile(), nil
		}
		text := paths.ReadFirstExisting(paths.ConfigExampleCandidates)
		if text == "" {
			text = assets.ConfigExample
		}
		if text != "" {
			if err := os.MkdirAll(filepath.Dir(paths.ConfigPath), 0o755); err != nil {
				return config.File{}, err
			}
			if err := os.WriteFile(paths.ConfigPath, []byte(text), 0o644); err != nil {
				return config.File{}, err
			}
			log.Successf("已从本地模板创建 %s", paths.ConfigPath)
		} else {
			log.Info("config.toml 不存在，正在下载远程模板...")
			downloadExample(log, ver)
		}
		if _, statErr := os.Stat(paths.ConfigPath); statErr == nil {
			log.Warning("已创建空配置模板，请在挂载的数据目录中填写账号信息后重试")
			return config.Load(paths.ConfigPath)
		}
		log.Error("无法创建配置文件")
		os.Exit(1)
	}
	return config.Load(paths.ConfigPath)
}

func emptyFile() config.File {
	return config.File{
		Settings: map[string]any{},
		AI:       map[string]any{},
		Account:  []map[string]any{},
	}
}

func downloadExample(log *logx.Logger, ver string) bool {
	client := &http.Client{Timeout: 30 * time.Second}
	for _, rawURL := range config.ExampleURLs {
		req, err := http.NewRequest(http.MethodGet, rawURL, nil)
		if err != nil {
			log.Debugf("下载远程模板失败 (%s): %s", rawURL, err)
			continue
		}
		req.Header.Set("User-Agent", "WeBan/"+ver)
		resp, err := client.Do(req)
		if err != nil {
			log.Debugf("下载远程模板失败 (%s): %s", rawURL, err)
			continue
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		resp.Body.Close()
		if readErr != nil || resp.StatusCode < 200 || resp.StatusCode >= 300 {
			if readErr == nil {
				readErr = fmt.Errorf("HTTP %d", resp.StatusCode)
			}
			log.Debugf("下载远程模板失败 (%s): %s", rawURL, readErr)
			continue
		}
		text := string(body)
		if err := config.ValidTOML(text); err != nil {
			log.Debugf("远程模板内容无效 (%s): %s", rawURL, err)
			continue
		}
		if err := os.MkdirAll(filepath.Dir(paths.ConfigPath), 0o755); err != nil {
			log.Debugf("下载远程模板失败 (%s): %s", rawURL, err)
			continue
		}
		if err := os.WriteFile(paths.ConfigPath, body, 0o644); err != nil {
			log.Debugf("下载远程模板失败 (%s): %s", rawURL, err)
			continue
		}
		log.Successf("远程模板已下载到 %s", paths.ConfigPath)
		return true
	}
	return false
}

func cliAccount(cli config.CLI) map[string]any {
	tenant := optOrEnv(cli.TenantName, "WB_TENANT_NAME")
	username := optOrEnv(cli.Username, "WB_USERNAME")
	userID := optOrEnv(cli.UserID, "WB_USER_ID")
	token := optOrEnv(cli.Token, "WB_TOKEN")
	if tenant != "" && username != "" {
		pass := username
		if cli.Password != nil && *cli.Password != "" {
			pass = *cli.Password
		} else if v, ok := os.LookupEnv("WB_PASSWORD"); ok && v != "" {
			pass = v
		}
		return map[string]any{"tenant_name": tenant, "username": username, "password": pass}
	}
	if tenant != "" && userID != "" && token != "" {
		return map[string]any{"tenant_name": tenant, "user_id": userID, "token": token}
	}
	return nil
}

func optOrEnv(p *string, key string) string {
	if p != nil && *p != "" {
		return *p
	}
	return strings.TrimSpace(os.Getenv(key))
}

func insertCLI(accounts []map[string]any, cliAcc map[string]any, tenant string) []map[string]any {
	var cliUser any
	if v, ok := cliAcc["username"]; ok {
		cliUser = v
	}
	kept := make([]map[string]any, 0, len(accounts))
	for _, a := range accounts {
		var au, at any
		if v, ok := a["username"]; ok {
			au = v
		}
		if v, ok := a["tenant_name"]; ok {
			at = v
		}
		if ident(au, cliUser) && ident(at, tenant) {
			continue
		}
		kept = append(kept, a)
	}
	return append([]map[string]any{cliAcc}, kept...)
}

func ident(a, b any) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	as, aok := a.(string)
	bs, bok := b.(string)
	if aok && bok {
		return as == bs
	}
	return fmt.Sprint(a) == fmt.Sprint(b)
}

func filterValid(accounts []map[string]any) []map[string]any {
	out := make([]map[string]any, 0, len(accounts))
	for _, a := range accounts {
		if config.Valid(a) {
			out = append(out, a)
		}
	}
	return out
}

func accountLabel(a map[string]any) string {
	if s := stringField(a, "username"); s != "" {
		return s
	}
	if s := stringField(a, "user_id"); s != "" {
		return s
	}
	return stringField(a, "tenant_name")
}

func promptAccount(log *logx.Logger) (map[string]any, bool) {
	fmt.Println("\n请输入账号信息：")
	tenant, err := term.Ask("  学校全称（如：北京交通大学）: ")
	if err != nil {
		log.Warning("输入被中断")
		return nil, false
	}
	user, err := term.Ask("  用户名（学号）: ")
	if err != nil {
		log.Warning("输入被中断")
		return nil, false
	}
	pass, err := term.Ask("  密码（默认同用户名）: ")
	if err != nil {
		log.Warning("输入被中断")
		return nil, false
	}
	tenant = strings.TrimSpace(tenant)
	user = strings.TrimSpace(user)
	pass = strings.TrimSpace(pass)
	if tenant == "" || user == "" {
		log.Error("学校全称和用户名不能为空")
		return nil, false
	}
	if pass == "" {
		pass = user
	}
	return map[string]any{"tenant_name": tenant, "username": user, "password": pass}, true
}

func saveAccount(log *logx.Logger, account map[string]any) error {
	tenant := config.AsText(account["tenant_name"])
	user := config.AsText(account["username"])
	pass := config.AsText(account["password"])
	dir := filepath.Dir(paths.ConfigPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	snippet := config.AccountSnippet(tenant, user, pass)
	if _, err := os.Stat(paths.ConfigPath); err == nil {
		f, err := os.OpenFile(paths.ConfigPath, os.O_APPEND|os.O_WRONLY, 0o644)
		if err != nil {
			return err
		}
		_, werr := f.WriteString(snippet)
		cerr := f.Close()
		if werr != nil {
			return werr
		}
		if cerr != nil {
			return cerr
		}
	} else {
		text := paths.ReadFirstExisting(paths.ConfigExampleCandidates)
		if text == "" {
			text = assets.ConfigExample
		}
		content := config.GeneratedHeader + snippet
		if text != "" {
			content = config.FillTemplate(text, tenant, user, pass)
		}
		if err := os.WriteFile(paths.ConfigPath, []byte(content), 0o644); err != nil {
			return err
		}
	}
	log.Successf("登录成功，账号已保存到 %s", paths.ConfigPath)
	return nil
}

func openEditor(log *logx.Logger, path string) error {
	log.Infof("配置文件路径: %s", path)
	var name string
	var args []string
	switch runtime.GOOS {
	case "windows":
		name, args = "notepad", []string{path}
	case "darwin":
		name, args = "open", []string{"-t", path}
	default:
		name, args = "xdg-open", []string{path}
	}
	cmd := exec.Command(name, args...)
	if err := cmd.Start(); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			log.Warning("无法打开编辑器，请手动编辑上述文件")
		} else {
			return err
		}
	}
	fmt.Println("编辑完成后按回车键继续...")
	_, err := term.Ask("")
	if err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	return nil
}

func captchaEndpoint(cli config.CLI, settings map[string]any) (string, string) {
	rawURL := ""
	if cli.CaptchaURL != nil && strings.TrimSpace(*cli.CaptchaURL) != "" {
		rawURL = *cli.CaptchaURL
	} else if v := strings.TrimSpace(os.Getenv("WB_CAPTCHA_URL")); v != "" {
		rawURL = v
	} else if raw := config.Get(nil, settings, "captcha_url", ""); !config.Falsy(raw) {
		rawURL = config.AsText(raw)
	}
	rawURL = strings.TrimRight(strings.TrimSpace(rawURL), "/")
	if rawURL == "" {
		port := "8765"
		if os.Getenv("WB_IMAGE_MODE") == "all" {
			if v := strings.TrimSpace(os.Getenv("WB_PORT")); v != "" {
				port = v
			}
		}
		rawURL = "http://" + net.JoinHostPort("127.0.0.1", port)
	}
	token := ""
	if cli.CaptchaToken != nil {
		token = *cli.CaptchaToken
	} else if v, ok := os.LookupEnv("WB_CAPTCHA_TOKEN"); ok {
		token = v
	} else if raw := config.Get(nil, settings, "captcha_token", ""); !config.Falsy(raw) {
		token = config.AsText(raw)
	}
	return rawURL, token
}

// prepareCaptcha 解析验证码服务地址，本机地址没有服务时在进程内启动一个。
func prepareCaptcha(cli config.CLI, settings map[string]any) (string, string, error) {
	capURL, capToken := captchaEndpoint(cli, settings)
	if err := ensureCaptchaService(capURL, capToken, cli, settings); err != nil {
		return "", "", err
	}
	return capURL, capToken, nil
}

func ensureCaptchaService(rawURL, token string, cli config.CLI, settings map[string]any) error {
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme != "http" || strings.Trim(u.Path, "/") != "" {
		return nil
	}
	if !isLoopbackHost(u.Hostname()) {
		return nil
	}
	portText := u.Port()
	if portText == "" {
		return nil
	}
	port, err := strconv.Atoi(portText)
	if err != nil || port <= 0 || port > 65535 {
		return nil
	}
	addr, started, err := server.StartLocal(server.LocalOptions{
		Host:        u.Hostname(),
		Port:        port,
		Token:       token,
		BrowserPath: browserSetting(cli.BrowserPath, "WB_BROWSER_PATH", settings, "browser_path"),
		CDPHost:     browserSetting(cli.CDPHost, "WB_CDP_HOST", settings, "cdp_host"),
		CDPPort:     cdpPortSetting(cli, settings),
	})
	if err != nil {
		return fmt.Errorf("启动本地验证码服务失败: %w", err)
	}
	log := logx.System()
	if started {
		log.Successf("本地验证码服务已启动：%s", addr)
	} else {
		log.Infof("使用已在运行的验证码服务：%s", addr)
	}
	return nil
}

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func browserSetting(cliValue *string, envKey string, settings map[string]any, key string) string {
	if cliValue != nil && strings.TrimSpace(*cliValue) != "" {
		return strings.TrimSpace(*cliValue)
	}
	if v := strings.TrimSpace(os.Getenv(envKey)); v != "" {
		return v
	}
	return strings.TrimSpace(config.AsText(config.Get(nil, settings, key, "")))
}

func cdpPortSetting(cli config.CLI, settings map[string]any) int {
	if cli.CDPPort != nil {
		return *cli.CDPPort
	}
	if v, ok := os.LookupEnv("WB_CDP_PORT"); ok {
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			return n
		}
	}
	if raw := config.Get(nil, settings, "cdp_port", 0); !config.Falsy(raw) {
		if n, err := config.AsInt(raw); err == nil {
			return n
		}
	}
	return 0
}

func workerCount(cli config.CLI, settings map[string]any, n int) (int, error) {
	var raw any
	if cli.MaxWorkers != nil {
		raw = *cli.MaxWorkers
	} else if v, ok := os.LookupEnv("WB_MAX_WORKERS"); ok {
		raw = v
	} else {
		raw = config.Get(nil, settings, "max_workers", 5)
	}
	workers, err := config.AsInt(raw)
	if err != nil {
		return 0, err
	}
	if n < workers {
		return n, nil
	}
	return workers, nil
}
