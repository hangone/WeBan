package app

import (
	"errors"
	"fmt"
	"os"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"

	"github.com/hangone/WeBan/internal/client"
	"github.com/hangone/WeBan/internal/config"
	"github.com/hangone/WeBan/internal/errs"
	"github.com/hangone/WeBan/internal/logx"
	"github.com/hangone/WeBan/internal/paths"
)

var answerSync sync.Mutex

func runAccounts(cli config.CLI, accounts []map[string]any, settings, ai map[string]any, nonInteractive bool, runTS string, workers int, parallel bool) error {
	log := logx.System()
	if parallel && len(accounts) > 1 {
		if workers < 1 {
			return errors.New("max_workers must be greater than 0")
		}
		log.Infof("使用多线程模式，最大并发数: %d", workers)
		return runParallel(cli, accounts, settings, ai, nonInteractive, runTS, workers)
	}
	log.Info("使用单线程模式，逐个执行")
	okN, badN := 0, 0
	for i, cfg := range accounts {
		if runAccount(cli, cfg, settings, ai, nonInteractive, runTS, i) {
			okN++
		} else {
			badN++
		}
	}
	log.Infof("所有账号执行完成！成功: %d，失败: %d", okN, badN)
	return nil
}

func runParallel(cli config.CLI, accounts []map[string]any, settings, ai map[string]any, nonInteractive bool, runTS string, workers int) error {
	sem := make(chan struct{}, workers)
	var wg sync.WaitGroup
	var mu sync.Mutex
	okN, badN := 0, 0
	for i, cfg := range accounts {
		wg.Add(1)
		sem <- struct{}{}
		go func(i int, cfg map[string]any) {
			defer wg.Done()
			defer func() { <-sem }()
			defer func() {
				if r := recover(); r != nil {
					logx.System().Errorf("[账号 %d] 线程执行异常: %v", i+1, r)
					mu.Lock()
					badN++
					mu.Unlock()
				}
			}()
			ok := runAccount(cli, cfg, settings, ai, nonInteractive, runTS, i)
			mu.Lock()
			if ok {
				okN++
			} else {
				badN++
			}
			mu.Unlock()
		}(i, cfg)
	}
	wg.Wait()
	logx.System().Infof("所有账号执行完成！成功: %d，失败: %d", okN, badN)
	return nil
}

func runAccount(cli config.CLI, account, settings, ai map[string]any, nonInteractive bool, runTS string, index int) (ok bool) {
	log := logx.System()
	defer func() {
		if r := recover(); r != nil {
			log.Errorf("运行失败: %v", r)
			fmt.Fprintf(os.Stderr, "%s", debug.Stack())
			ok = false
		}
	}()
	tenant := config.Stripped(account, "tenant_name")
	username := config.Stripped(account, "username")
	userID := stringField(account, "user_id")
	token := stringField(account, "token")
	password := stringField(account, "password")
	if password == "" {
		password = username
	}
	name := username
	if name == "" {
		name = userID
	}
	if name == "" {
		name = fmt.Sprintf("account_%d", index)
	}
	log = log.With(name)

	studyMode := config.AsText(cliOrEnv("study_mode", cli.StudyMode != nil, strPtr(cli.StudyMode), config.Get(account, settings, "study_mode", "true")))
	examMode := config.AsText(cliOrEnv("exam_mode", cli.ExamMode != nil, strPtr(cli.ExamMode), config.Get(account, settings, "exam_mode", "true")))
	randomRaw := cliOrEnv("random_answer", cli.RandomAnswer != nil, strPtr(cli.RandomAnswer), config.Get(account, settings, "random_answer", true))
	randomAnswer := config.AsBool(randomRaw)
	if nonInteractive && !randomAnswer {
		log.Warning("无交互模式下强制启用随机作答（random_answer=true）")
		randomAnswer = true
	}
	studyTime := config.AsText(cliOrEnv("study_time", cli.StudyTime != nil, strPtr(cli.StudyTime), config.Get(account, settings, "study_time", "20,10")))
	speedRaw := cliOrEnv("video_speed", cli.VideoSpeed != nil, floatPtr(cli.VideoSpeed), config.Get(account, settings, "video_speed", 2))
	videoSpeed, err := config.AsFloat(speedRaw)
	if err != nil {
		classify(log, err)
		return false
	}
	examQuestionTime := config.AsText(cliOrEnv("exam_question_time", cli.ExamQuestionTime != nil, strPtr(cli.ExamQuestionTime), config.Get(account, settings, "exam_question_time", "3,3")))
	rateRaw := cliOrEnv("exam_submit_match_rate", cli.ExamSubmitMatchRate != nil, intPtr(cli.ExamSubmitMatchRate), config.Get(account, settings, "exam_submit_match_rate", 90))
	examRate, err := config.AsInt(rateRaw)
	if err != nil {
		classify(log, err)
		return false
	}
	debug := accountDebug(cli, account, settings)
	jupiterRaw := cliOrEnv("jupiter_fallback", cli.JupiterFallback != nil, strPtr(cli.JupiterFallback), config.Get(account, settings, "jupiter_fallback", false))
	jupiter := jupiterOn(jupiterRaw)

	remove, err := logx.AddAccountFile(name, paths.Join(paths.LogsDir, name, "weban-"+runTS+".log"))
	if err != nil {
		classify(log, err)
		return false
	}
	defer remove()

	done, err := runClient(log, ai, tenant, username, password, userID, token, settings, debug, videoSpeed, jupiter, studyTime, studyMode, examMode, randomAnswer, examQuestionTime, examRate)
	if err != nil {
		classify(log, err)
		return false
	}
	return done
}

func runClient(log *logx.Logger, ai map[string]any, tenant, username, password, userID, token string, settings map[string]any, debug bool, videoSpeed float64, jupiter bool, studyTime, studyMode, examMode string, randomAnswer bool, examQuestionTime string, examRate int) (bool, error) {
	opts := client.Options{
		TenantName:      tenant,
		Log:             log,
		CaptchaURL:      config.AsText(config.Get(nil, settings, "captcha_url", "http://127.0.0.1:8765")),
		CaptchaToken:    config.AsText(config.Get(nil, settings, "captcha_token", "")),
		Debug:           debug,
		AI:              ai,
		VideoSpeed:      videoSpeed,
		JupiterFallback: jupiter,
	}
	if token != "" && userID != "" {
		log.Infof("使用 Token 登录（%s）", tenant)
		opts.User = map[string]any{"userId": userID, "token": token}
	} else if tenant != "" && username != "" {
		log.Infof("使用密码登录（%s）", tenant)
		opts.Account = username
		opts.Password = password
	} else {
		log.Error("缺少必要的配置信息: 需要填写 tenant_name 和 username，或 tenant_name + user_id + token")
		return false, nil
	}
	c, err := client.New(opts)
	if err != nil {
		return false, err
	}
	user, err := c.Login()
	if err != nil {
		return false, err
	}
	if user == nil {
		log.Error("登录失败")
		return false, nil
	}
	log.Infof("登录成功（%s），模拟打开首页", tenant)
	if err := c.SimulateHomePage(); err != nil {
		return false, err
	}
	log.Info("登录成功，开始同步答案")
	if err := withAnswerSync(c.SyncAnswers); err != nil {
		return false, err
	}
	c.ExamMode = examMode
	if err := c.RunProjectCycle(studyTime, studyMode, examMode, randomAnswer, examQuestionTime, examRate); err != nil {
		return false, err
	}
	log.Info("最终同步答案")
	if err := withAnswerSync(c.SyncAnswers); err != nil {
		return false, err
	}
	log.Success("执行完成")
	return true, nil
}

func withAnswerSync(fn func() error) error {
	answerSync.Lock()
	defer answerSync.Unlock()
	return fn()
}

func classify(log *logx.Logger, err error) {
	if err == nil {
		return
	}
	var blocked *errs.AccountBlocked
	if errors.As(err, &blocked) {
		log.Errorf("账号受限: %s", err.Error())
		return
	}
	if isPerm(err) {
		log.Errorf("文件访问被拒绝: %s", err.Error())
		return
	}
	var num *strconv.NumError
	if errors.As(err, &num) {
		log.Errorf("参数错误: %s", err.Error())
		return
	}
	if plainRuntime(err) {
		log.Errorf("运行时错误: %s", err.Error())
		return
	}
	log.Errorf("运行失败: %s", err.Error())
	fmt.Fprintf(os.Stderr, "%s", debug.Stack())
}

func isPerm(err error) bool {
	if os.IsPermission(err) {
		return true
	}
	var pe *os.PathError
	if errors.As(err, &pe) && os.IsPermission(pe) {
		return true
	}
	var le *os.LinkError
	if errors.As(err, &le) && os.IsPermission(le) {
		return true
	}
	return errors.Is(err, os.ErrPermission)
}

func plainRuntime(err error) bool {
	for err != nil {
		switch fmt.Sprintf("%T", err) {
		case "*errors.errorString":
			return true
		case "*fmt.wrapError":
			err = errors.Unwrap(err)
		default:
			return false
		}
	}
	return false
}

func cliOrEnv(key string, set bool, cliVal, def any) any {
	if set {
		return cliVal
	}
	if v, ok := os.LookupEnv("WB_" + strings.ToUpper(key)); ok {
		return v
	}
	return def
}

func strPtr(p *string) any {
	if p == nil {
		return ""
	}
	return *p
}

func intPtr(p *int) any {
	if p == nil {
		return 0
	}
	return *p
}

func floatPtr(p *float64) any {
	if p == nil {
		return 0
	}
	return *p
}

func stringField(m map[string]any, key string) string {
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	s, ok := v.(string)
	if !ok {
		return ""
	}
	return s
}

func accountDebug(cli config.CLI, account, settings map[string]any) bool {
	if cli.Debug {
		return true
	}
	if v, ok := os.LookupEnv("WB_DEBUG"); ok {
		return config.Truthy(v)
	}
	return config.AsBool(config.Get(account, settings, "debug", false))
}

func jupiterOn(v any) bool {
	if _, ok := v.(float64); ok {
		return false
	}
	switch strings.ToLower(config.AsText(v)) {
	case "1", "true", "yes":
		return true
	default:
		return false
	}
}
