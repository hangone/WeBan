package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/hangone/WeBan/internal/config"
	"github.com/hangone/WeBan/internal/course"
	"github.com/hangone/WeBan/internal/jsonx"
	"github.com/hangone/WeBan/internal/term"
)

const browserUA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/148.0.0.0 Safari/537.36"

func (c *Client) RunExam(examMode string, randomAnswer bool, examQuestionTime string, examSubmitMatchRate int, onlyProject map[string]any) error {
	base, upper, err := parseExamTime(examQuestionTime)
	if err != nil {
		return err
	}
	c.ExamMode = examMode
	answers, err := c.loadAnswers(false)
	if err != nil {
		if _, ok := err.(*AnswerBankError); ok {
			c.log.Errorf("%s，已跳过考试", err.Error())
			return nil
		}
		return err
	}
	var projects []map[string]any
	if onlyProject != nil {
		projects = []map[string]any{onlyProject}
	} else {
		projects, err = c.projectList()
		if err != nil {
			return err
		}
	}
	if len(projects) == 0 {
		c.log.Warning("当前没有进行中的项目可考试。")
	}
	for _, project := range projects {
		name := valueString(project["projectName"])
		startable, notice := projectStartable(project)
		if !startable {
			if notice == "" {
				notice = "项目尚未开放，暂不可考试"
			}
			c.log.Warningf("%s：%s，跳过", name, notice)
			continue
		}
		c.log.Infof("开始考试项目 %s", name)
		userProjectID := valueString(project["userProjectId"])
		plansRes, err := c.api.ExamListPlan(userProjectID)
		if err != nil {
			return err
		}
		if !jsonx.CodeOK(plansRes, true) {
			c.log.Errorf("获取考试计划失败：%s", dump(plansRes))
			return nil
		}
		plans, err := listOf(plansRes, "data")
		if err != nil {
			return err
		}
		for _, raw := range plans {
			plan, ok := raw.(map[string]any)
			if !ok {
				return fmt.Errorf("'dict' object has no attribute 'get'")
			}
			if err := c.oneExam(plan, name, base, upper, randomAnswer, examMode, examSubmitMatchRate, answers); err != nil {
				return err
			}
		}
	}
	return nil
}

func parseExamTime(spec string) (int, int, error) {
	parts := strings.Split(spec, ",")
	if len(parts) < 1 || len(parts) > 2 {
		return 0, 0, fmt.Errorf("exam_question_time 格式无效：需要 1 至 2 个非负整数，当前为 %q", spec)
	}
	values := make([]int, len(parts))
	for i, part := range parts {
		text := strings.TrimSpace(part)
		if !allDigits(text) {
			return 0, 0, fmt.Errorf("exam_question_time 格式无效：需要 1 至 2 个非负整数，当前为 %q", spec)
		}
		n, err := strconv.Atoi(text)
		if err != nil {
			return 0, 0, fmt.Errorf("exam_question_time 格式无效：需要 1 至 2 个非负整数，当前为 %q", spec)
		}
		values[i] = n
	}
	upper := 0
	if len(values) == 2 {
		upper = values[1]
	}
	return values[0], upper, nil
}

type examBankQuestion struct {
	question map[string]any
	ids      []string
}

func bankOptionIDs(question map[string]any, bank map[string]struct{}) ([]string, error) {
	options, err := subscriptList(question, "optionList")
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, raw := range options {
		opt, ok := raw.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("'%T' object is not subscriptable", raw)
		}
		content, ok := opt["content"]
		if !ok {
			return nil, fmt.Errorf("'content'")
		}
		if _, hit := bank[course.CleanText(valueString(content))]; hit {
			optID, ok := opt["id"]
			if !ok {
				return nil, fmt.Errorf("'id'")
			}
			ids = append(ids, valueString(optID))
		}
	}
	return ids, nil
}

func (c *Client) clearUnsubmittedPaper(userExamPlanID, planName string) {
	before, err := c.api.ExamBeforePaper(userExamPlanID)
	if err != nil {
		c.log.Warningf("%s 清除未提交试卷失败：%s", planName, err.Error())
		return
	}
	existed := false
	if data, ok := before["data"].(map[string]any); ok {
		existed = config.AsBool(data["isExistedNotSubmit"])
	}
	if !existed {
		existed = config.AsBool(before["isExistedNotSubmit"])
	}
	if !existed {
		return
	}
	res, err := c.api.ExamPreparePaper(userExamPlanID)
	if err != nil {
		c.log.Warningf("%s 清除未提交试卷失败：%s", planName, err.Error())
		return
	}
	if !jsonx.CodeOK(res, true) {
		c.log.Warningf("%s 清除未提交试卷失败：%s", planName, dump(res))
		return
	}
	c.log.Infof("%s 已清除未提交的考试记录", planName)
}

func (c *Client) oneExam(plan map[string]any, projectName string, base, upper int, randomAnswer bool, examMode string, matchRateLimit int, answers answerBank) error {
	planNameRaw, ok := plan["examPlanName"]
	if !ok {
		return fmt.Errorf("'examPlanName'")
	}
	planName := projectName + "/" + valueString(planNameRaw)
	odd := jsonx.Float(getOr(plan, "examOddNum", 0))
	finishNum := jsonx.Float(getOr(plan, "examFinishNum", 0))
	examScore := getOr(plan, "examScore", 0)
	passScore := getOr(plan, "passScore", 0)
	var fullScore any = 100
	if finishNum > 0 {
		id, ok := plan["id"]
		if !ok {
			return fmt.Errorf("'id'")
		}
		pp, err := c.api.ExamPreparePaper(valueString(id))
		if err != nil {
			if isBlocked(err) || !isNet(err) {
				return err
			}
		} else {
			score, err := paperScore(pp)
			if err != nil {
				return err
			}
			if score != nil {
				fullScore = score
			}
		}
		c.log.Infof("%s 已考过 %s/%s 次，最高 %s/%s（及格线 %s）",
			planName, fmtNum(finishNum), fmtNum(odd), fmtNum(examScore), fmtNum(fullScore), fmtNum(passScore))
	} else if odd > 0 {
		c.log.Infof("%s 未考试，可考 %s 次", planName, fmtNum(odd))
	}
	if odd <= 0 {
		c.log.Infof("%s 无剩余考试机会，跳过", planName)
		return nil
	}
	scoreN, sok := asFloat(examScore)
	passN, pok := asFloat(passScore)
	fullN, fok := asFloat(fullScore)
	if !sok || !pok || !fok {
		return fmt.Errorf("'>=' not supported")
	}
	if examMode == "true" && finishNum > 0 && scoreN >= passN {
		c.log.Infof("%s 已及格 (%s分 >= %s分)，跳过", planName, fmtNum(examScore), fmtNum(passScore))
		return nil
	}
	if examMode == "perfect" && finishNum > 0 && scoreN >= fullN {
		c.log.Infof("%s 已满分 (%s分)，跳过", planName, fmtNum(examScore))
		return nil
	}
	if examMode == "perfect" && odd <= 1 {
		c.log.Warningf("%s 只剩 %s 次考试机会，但 perfect 模式需要满分", planName, fmtNum(odd))
	}
	if examMode == "true" && finishNum > 0 {
		c.log.Infof("%s 已完成 %s 次，%s 继续考试以争取更好成绩", planName, fmtNum(finishNum), planName)
	}
	planID, ok := plan["id"]
	if !ok {
		return fmt.Errorf("'id'")
	}
	examPlanID, ok := plan["examPlanId"]
	if !ok {
		return fmt.Errorf("'examPlanId'")
	}
	userExamPlanID := valueString(planID)
	before, err := c.api.ExamBeforePaper(userExamPlanID)
	if err != nil {
		return err
	}
	if !jsonx.CodeOK(before, true) {
		c.log.Errorf("考试项目 %s 获取考试记录失败：%s", planName, dump(before))
	}
	prepareRes, err := c.api.ExamPreparePaper(userExamPlanID)
	if err != nil {
		return err
	}
	if !jsonx.CodeOK(prepareRes, true) {
		if detailIs(prepareRes, "14") {
			c.log.Warningf("%s 课程学习未完成，无法考试；请先完成该项目的课程学习", planName)
		} else {
			c.log.Errorf("获取考试信息失败：%s", dump(prepareRes))
		}
		return nil
	}
	prepare, ok := prepareRes["data"].(map[string]any)
	if !ok {
		return fmt.Errorf("'data'")
	}
	for _, key := range []string{"realName", "userIDLabel", "questionNum", "paperScore", "answerTime"} {
		if _, ok := prepare[key]; !ok {
			return fmt.Errorf("'%s'", key)
		}
	}
	c.log.Infof("考试信息：用户：%s，ID：%s，题目数：%s，试卷总分：%s，限时 %s 分钟",
		valueString(prepare["realName"]), valueString(prepare["userIDLabel"]), valueString(prepare["questionNum"]),
		valueString(prepare["paperScore"]), valueString(prepare["answerTime"]))

	planStart := time.Now()
	paperRes, err := c.api.ExamStartPaper(userExamPlanID)
	if err != nil {
		return err
	}
	if !jsonx.CodeOK(paperRes, true) {
		c.log.Errorf("获取考试题目失败：%s", dump(paperRes))
		if detailIs(paperRes, "10018") {
			c.log.Warningf("考试项目 %s 需要手动处理，请在网站上开启一次考试后重试", planName)
		}
		return nil
	}
	paper := jsonx.Map(paperRes["data"])
	questions, err := listOf(paper, "questionList")
	if err != nil {
		if _, ok := paper["questionList"]; !ok {
			questions = nil
		} else {
			return err
		}
	}
	var have []examBankQuestion
	var miss []map[string]any
	for _, raw := range questions {
		q, ok := raw.(map[string]any)
		if !ok {
			return fmt.Errorf("'dict' object has no attribute 'get'")
		}
		title, ok := q["title"]
		if !ok {
			return fmt.Errorf("'title'")
		}
		var ids []string
		if bank, found := answers[course.CleanText(valueString(title))]; found {
			ids, err = bankOptionIDs(q, bank)
			if err != nil {
				return err
			}
		}
		if len(ids) > 0 {
			have = append(have, examBankQuestion{question: q, ids: ids})
			continue
		}
		miss = append(miss, q)
	}
	matchRate := 0.0
	if len(questions) > 0 {
		matchRate = float64(len(have)) / float64(len(questions)) * 100
	}
	c.log.Infof("题目总数：%s，有答案的题目数：%d，无答案的题目数：%d，题库匹配率：%.1f%%",
		valueString(prepare["questionNum"]), len(have), len(miss), matchRate)
	if examMode == "perfect" && matchRate < 100 && !randomAnswer {
		c.log.Warningf("题库匹配率 %.1f%% 不足 100%%，perfect 模式下手动作答可能存在风险", matchRate)
	}
	if matchRate < float64(matchRateLimit) && !randomAnswer {
		c.log.Errorf("题库匹配率 %.1f%% 低于阈值 %d%%，且 random_answer=false，放弃交卷", matchRate, matchRateLimit)
		c.clearUnsubmittedPaper(userExamPlanID, planName)
		return nil
	}
	for i, question := range miss {
		typeLabel := "未知"
		if v, ok := question["typeLabel"]; ok {
			typeLabel = valueString(v)
		}
		title := valueString(question["title"])
		var ids []string
		var useTime int
		if aiOn(c.ai) {
			found, err := c.aiSearch(question)
			if err != nil {
				return err
			}
			if len(found) > 0 {
				ids = found
				roll, err := randUpTo(upper)
				if err != nil {
					return err
				}
				useTime = base + roll
				c.log.Infof("[%d/%d] AI 搜题作答成功 (%s)，等待 %s: %s...",
					i+1, len(miss), typeLabel, formatDuration(float64(useTime)), runePrefix(title, 40))
				if err := sleepSec(float64(useTime)); err != nil {
					return err
				}
			}
		}
		if len(ids) == 0 && (randomAnswer || term.NonInteractive()) {
			ids = autoSelect(question)
			roll, err := randUpTo(upper)
			if err != nil {
				return err
			}
			useTime = base + roll
			c.log.Infof("[%d/%d] 随机作答 (%s)，等待 %s: %s...",
				i+1, len(miss), typeLabel, formatDuration(float64(useTime)), runePrefix(title, 40))
			if err := sleepSec(float64(useTime)); err != nil {
				return err
			}
		} else if len(ids) == 0 {
			c.log.Infof("[%d/%d] 题目不在题库中，请手动选择答案", i+1, len(miss))
			fmt.Printf("题目类型：%s，题目标题：%s\n", typeLabel, title)
			options, err := subscriptList(question, "optionList")
			if err != nil {
				return err
			}
			for j, raw := range options {
				opt, ok := raw.(map[string]any)
				if !ok {
					return fmt.Errorf("'%T' object is not subscriptable", raw)
				}
				content, ok := opt["content"]
				if !ok {
					return fmt.Errorf("'content'")
				}
				fmt.Printf("%d. %s\n", j+1, valueString(content))
			}
			start := time.Now()
			for len(ids) == 0 {
				who := "未知"
				if v, ok := c.api.User["realName"]; ok {
					who = valueString(v)
				}
				line, err := c.prompt(fmt.Sprintf("[%s] 请输入答案序号（多个选项用英文逗号分隔，如 1,2,3,4）：", who))
				if err != nil {
					return err
				}
				line = strings.ReplaceAll(strings.ReplaceAll(line, " ", ""), "，", ",")
				var picks []string
				for _, part := range strings.Split(line, ",") {
					part = strings.TrimSpace(part)
					if part != "" {
						picks = append(picks, part)
					}
				}
				valid := true
				var nums []int
				for _, part := range picks {
					if !allDigits(part) {
						valid = false
						break
					}
					n, err := strconv.Atoi(part)
					if err != nil {
						return err
					}
					if n < 1 || n > len(options) {
						valid = false
						break
					}
					nums = append(nums, n)
				}
				if valid {
					for _, n := range nums {
						opt, ok := options[n-1].(map[string]any)
						if !ok {
							return fmt.Errorf("'%T' object is not subscriptable", options[n-1])
						}
						optID, ok := opt["id"]
						if !ok {
							return fmt.Errorf("'id'")
						}
						content, ok := opt["content"]
						if !ok {
							return fmt.Errorf("'content'")
						}
						ids = append(ids, valueString(optID))
						c.log.Infof("选择答案：%d，内容：%s", n, valueString(content))
					}
				} else {
					c.log.Error("输入无效，请重新输入（序号需为数字且在选项范围内）")
					ids = nil
				}
			}
			useTime = roundToEven(time.Since(start).Seconds())
		}
		qid, ok := question["id"]
		if !ok {
			return fmt.Errorf("'id'")
		}
		if len(ids) == 0 {
			return fmt.Errorf("题目未选择任何选项，无法保存空答案")
		}
		c.log.Info("正在提交当前答案")
		okRec, err := c.recordAnswer(userExamPlanID, valueString(qid), useTime, ids, valueString(examPlanID))
		if err != nil {
			return err
		}
		if !okRec {
			return fmt.Errorf("答题失败，请重新考试：%s", dump(question))
		}
	}
	if len(have) > 0 {
		c.log.Infof("开始答题库中的题目，共 %d 道题目", len(have))
	}
	for i, item := range have {
		question := item.question
		c.log.Infof("[%d/%d] 题目在题库中，开始答题", i+1, len(have))
		typeLabel, ok := question["typeLabel"]
		if !ok {
			return fmt.Errorf("'typeLabel'")
		}
		title, ok := question["title"]
		if !ok {
			return fmt.Errorf("'title'")
		}
		c.log.Infof("题目类型：%s，题目标题：%s", valueString(typeLabel), valueString(title))
		ids := item.ids
		roll, err := randUpTo(upper)
		if err != nil {
			return err
		}
		useTime := base + roll
		c.log.Infof("等待 %s，模拟答题中...", formatDuration(float64(useTime)))
		if err := sleepSec(float64(useTime)); err != nil {
			return err
		}
		qid, ok := question["id"]
		if !ok {
			return fmt.Errorf("'id'")
		}
		okRec, err := c.recordAnswer(userExamPlanID, valueString(qid), useTime, ids, valueString(examPlanID))
		if err != nil {
			return err
		}
		if !okRec {
			return fmt.Errorf("答题失败，请重新考试：%s", dump(question))
		}
	}
	c.log.Info("完成考试，正在提交试卷...")
	submit, err := c.api.ExamSubmitPaper(userExamPlanID)
	if err != nil {
		return err
	}
	if !jsonx.CodeOK(submit, true) {
		return fmt.Errorf("提交试卷失败，请重新考试：%s", dump(submit))
	}
	data, ok := submit["data"].(map[string]any)
	if !ok {
		return fmt.Errorf("'data'")
	}
	score, ok := data["score"]
	if !ok {
		return fmt.Errorf("'score'")
	}
	c.log.Successf("试卷提交成功，考试完成，成绩：%s 分", valueString(score))
	c.updateExamETA(time.Since(planStart).Seconds())
	return nil
}

func paperScore(pp map[string]any) (any, error) {
	raw, ok := pp["data"]
	if !ok {
		return nil, nil
	}
	if raw == nil {
		return nil, fmt.Errorf("'NoneType' object has no attribute 'get'")
	}
	data, ok := raw.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("'%T' object has no attribute 'get'", raw)
	}
	if v, ok := data["paperScore"]; ok {
		return v, nil
	}
	return nil, nil
}

func (c *Client) updateExamETA(elapsed float64) {
	if elapsed <= 0 {
		return
	}
	if !c.etaExamSet {
		c.etaExam = elapsed
		c.etaExamSet = true
		return
	}
	c.etaExam = 0.7*c.etaExam + 0.3*elapsed
}

func subscriptList(m map[string]any, key string) ([]any, error) {
	raw, ok := m[key]
	if !ok {
		return nil, fmt.Errorf("'%s'", key)
	}
	if raw == nil {
		return nil, fmt.Errorf("'NoneType' object is not iterable")
	}
	s, ok := raw.([]any)
	if !ok {
		return nil, fmt.Errorf("'%T' object is not iterable", raw)
	}
	return s, nil
}

func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

func autoSelect(question map[string]any) []string {
	options := jsonx.Slice(question["optionList"])
	if len(options) == 0 {
		return nil
	}
	qtype := getOr(question, "type", 1)
	if equalsNumber(qtype, 2) {
		ids := make([]string, 0, len(options))
		for _, raw := range options {
			ids = append(ids, valueString(jsonx.Map(raw)["id"]))
		}
		return ids
	}
	n, err := randUpTo(len(options) - 1)
	if err != nil || n < 0 || n >= len(options) {
		n = 0
	}
	return []string{valueString(jsonx.Map(options[n])["id"])}
}

func equalsNumber(v any, n float64) bool {
	if b, ok := v.(bool); ok {
		if b {
			return n == 1
		}
		return n == 0
	}
	f, ok := asFloat(v)
	return ok && f == n
}

func (c *Client) recordAnswer(userExamPlanID, questionID string, useTime int, answerIDs []string, examPlanID string) (bool, error) {
	res, err := c.api.ExamRecordQuestion(userExamPlanID, questionID, useTime, answerIDs, examPlanID)
	if err != nil {
		return false, err
	}
	if !jsonx.CodeOK(res, true) {
		c.log.Errorf("答题失败，请重新开启考试：%s", dump(res))
		return false, nil
	}
	c.log.Info("保存答案成功")
	return true, nil
}

func runePrefix(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		r = r[:n]
	}
	return string(r)
}

func aiOn(cfg map[string]any) bool {
	if len(cfg) == 0 {
		return false
	}
	v, ok := cfg["enable"]
	if !ok {
		return false
	}
	switch t := v.(type) {
	case bool:
		return t
	case string:
		switch strings.ToLower(strings.TrimSpace(t)) {
		case "1", "true", "yes":
			return true
		default:
			return false
		}
	default:
		return hasValue(v)
	}
}

func (c *Client) aiSearch(question map[string]any) ([]string, error) {
	if !aiOn(c.ai) {
		return nil, nil
	}
	apiKey := strings.TrimSpace(jsonx.String(getOr(c.ai, "api_key", "")))
	baseURL := strings.TrimSpace(jsonx.String(getOr(c.ai, "base_url", "https://api.deepseek.com")))
	model := strings.TrimSpace(jsonx.String(getOr(c.ai, "model", "deepseek-v4-pro")))
	timeout := 60
	if v, ok := c.ai["timeout"]; ok {
		timeout = jsonx.Int(v)
	}
	maxRetries := 2
	if v, ok := c.ai["max_retries"]; ok {
		maxRetries = jsonx.Int(v)
	}
	if apiKey == "" && !c.aiKeyWarned {
		c.log.Warning("AI 搜题已启用，但未配置 api_key")
		c.aiKeyWarned = true
	}
	title := jsonx.String(getOr(question, "title", ""))
	typeLabel := "未知"
	if v, ok := question["typeLabel"]; ok {
		typeLabel = valueString(v)
	}
	options := jsonx.Slice(question["optionList"])
	lines := make([]string, len(options))
	for i, raw := range options {
		lines[i] = fmt.Sprintf("%d. %s", i+1, valueString(jsonx.Map(raw)["content"]))
	}
	optionsStr := strings.Join(lines, "\n")
	prompt := fmt.Sprintf("你是一个在线教育考试答题助手。请根据题目和选项，给出正确答案。\n\n【题目类型】%s\n\n【题目】%s\n\n【选项】\n%s\n\n【规则】\n1. 单选题/判断题：answers 只能包含 1 个选项序号\n2. 多选题：answers 包含所有正确选项的序号\n3. 选项序号为 1-based，有效范围：1~%d\n\n【输出格式】严格输出一个 JSON 对象，不要输出任何其他内容：\n{\"answers\":[1],\"reason\":\"理由\"}",
		typeLabel, title, optionsStr, len(options))
	c.log.Infof("AI 搜题：%s...", runePrefix(title, 40))
	payload := map[string]any{
		"model": model,
		"messages": []any{
			map[string]any{"role": "user", "content": prompt},
		},
		"temperature":     0,
		"response_format": map[string]any{"type": "json_object"},
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(payload); err != nil {
		return nil, err
	}
	body := bytes.TrimRight(buf.Bytes(), "\n")
	endpoint := strings.TrimRight(baseURL, "/") + "/chat/completions"
	var content string
	for attempt := 1; attempt <= maxRetries; attempt++ {
		text, err := c.postAI(endpoint, apiKey, body, timeout)
		if err != nil {
			if attempt < maxRetries {
				wait := attempt * 2
				c.log.Warningf("AI 搜题第 %d 次请求失败，%ds 后重试：%s", attempt, wait, err.Error())
				time.Sleep(time.Duration(wait) * time.Second)
				continue
			}
			c.log.Errorf("AI 搜题请求失败（已重试 %d 次）：%s", maxRetries, err.Error())
			return nil, nil
		}
		content = text
		break
	}
	if content == "" {
		return nil, nil
	}
	raw := parseAIAnswer(content)
	if raw == nil {
		c.log.Warningf("AI 返回内容解析失败，原始内容：%s", runePrefix(content, 200))
		return nil, nil
	}
	var ids []string
	for _, idx := range raw {
		val, ok := intOf(idx)
		if !ok {
			continue
		}
		if val >= 1 && val <= len(options) {
			opt := jsonx.Map(options[val-1])
			ids = append(ids, valueString(opt["id"]))
			c.log.Infof("AI 推荐：%d. %s", val, valueString(opt["content"]))
		} else {
			c.log.Warningf("AI 返回的选项序号 %d 超出范围 1~%d，忽略", val, len(options))
		}
	}
	if len(ids) == 0 {
		c.log.Warning("AI 返回的答案未能匹配任何有效选项")
	}
	return ids, nil
}

func (c *Client) postAI(endpoint, apiKey string, body []byte, timeout int) (string, error) {
	ctx := context.Background()
	var cancel context.CancelFunc
	if timeout > 0 {
		ctx, cancel = context.WithTimeout(ctx, time.Duration(timeout)*time.Second)
		defer cancel()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", browserUA)
	req.Header.Set("Accept", "application/json, text/plain, */*")
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var data map[string]any
	if err := json.Unmarshal(respBody, &data); err != nil {
		return "", err
	}
	if usage := jsonx.Map(data["usage"]); len(usage) > 0 {
		c.log.Debugf("AI token 用量 — prompt: %s, completion: %s, total: %s",
			usageField(usage, "prompt_tokens"), usageField(usage, "completion_tokens"), usageField(usage, "total_tokens"))
	}
	choices := jsonx.Slice(data["choices"])
	if len(choices) == 0 {
		return "", fmt.Errorf("choices")
	}
	msg := jsonx.Map(jsonx.Map(choices[0])["message"])
	text, ok := msg["content"].(string)
	if !ok {
		return "", fmt.Errorf("content")
	}
	return strings.TrimSpace(text), nil
}

func usageField(m map[string]any, key string) string {
	v, ok := m[key]
	if !ok || v == nil {
		return "?"
	}
	return fmtNum(v)
}

func intOf(v any) (int, bool) {
	switch t := v.(type) {
	case float64:
		return int(t), true
	case int:
		return t, true
	case string:
		n, err := strconv.Atoi(strings.TrimSpace(t))
		return n, err == nil
	case json.Number:
		n, err := t.Int64()
		return int(n), err == nil
	default:
		return 0, false
	}
}

var (
	aiFenceRe   = regexp.MustCompile("(?s)```(?:json)?\\s*(.*?)\\s*```")
	aiAnswersRe = regexp.MustCompile(`"answers"\s*:\s*\[([\d\s,]+)\]`)
)

func parseAIAnswer(content string) []any {
	jsonStr := content
	if strings.Contains(jsonStr, "```") {
		if m := aiFenceRe.FindStringSubmatch(jsonStr); m != nil {
			jsonStr = strings.TrimSpace(m[1])
		}
	}
	var data map[string]any
	if err := json.Unmarshal([]byte(jsonStr), &data); err == nil {
		if answers, ok := data["answers"].([]any); ok && len(answers) > 0 {
			return answers
		}
	}
	if m := aiAnswersRe.FindStringSubmatch(jsonStr); m != nil {
		var out []any
		for _, part := range strings.Split(m[1], ",") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			n, err := strconv.Atoi(part)
			if err != nil {
				return nil
			}
			out = append(out, float64(n))
		}
		if len(out) > 0 {
			return out
		}
	}
	return nil
}
