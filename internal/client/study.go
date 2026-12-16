package client

import (
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/hangone/WeBan/internal/api"
	"github.com/hangone/WeBan/internal/course"
	"github.com/hangone/WeBan/internal/jsonx"
)

func (c *Client) RunProjectCycle(studyTime, studyMode, examMode string, randomAnswer bool, examQuestionTime string, examSubmitMatchRate int) error {
	study := studyMode != "false"
	exam := examMode != "false"
	if !study && !exam {
		c.log.Info("学习与考试均未开启，跳过")
		return nil
	}
	if study {
		mode := map[string]string{"true": "正常", "force": "强制重新学习"}[studyMode]
		if mode == "" {
			mode = studyMode
		}
		c.log.Infof("学习模式: %s", mode)
	}
	if exam {
		mode := map[string]string{"true": "正常", "perfect": "追求满分", "force": "强制重考"}[examMode]
		if mode == "" {
			mode = examMode
		}
		c.log.Infof("考试模式: %s", mode)
	}
	projects, err := c.projectList()
	if err != nil {
		return err
	}
	if len(projects) == 0 {
		c.log.Warning("当前没有进行中的项目。")
		return nil
	}
	for _, project := range projects {
		name := valueString(getOr(project, "projectName", "未知项目"))
		userProjectID := valueString(getOr(project, "userProjectId", ""))
		c.log.Infof("===== 开始处理项目：%s =====", name)
		if userProjectID == "" {
			c.log.Warningf("%s：缺少 userProjectId，跳过", name)
			continue
		}
		if study {
			if err := c.RunStudy(studyTime, studyMode, project); err != nil {
				return err
			}
		}
		if exam {
			if err := c.RunExam(examMode, randomAnswer, examQuestionTime, examSubmitMatchRate, project); err != nil {
				return err
			}
		}
	}
	return nil
}

func (c *Client) RunStudy(studyTime, studyMode string, onlyProject map[string]any) error {
	base, upper, err := parseStudyTime(studyTime)
	if err != nil {
		return err
	}
	c.studyBase, c.studyUpper = base, upper
	c.log.Infof("每门课学习时长: %s~%s", formatDuration(float64(c.studyBase)), formatDuration(float64(c.studyBase+c.studyUpper)))
	c.studyForce = studyMode == "force"

	answers, err := c.loadAnswers(true)
	if err != nil {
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
		c.log.Warning("当前没有进行中的学习项目。")
	}
	for _, task := range projects {
		nameRaw, ok := task["projectName"]
		if !ok {
			return fmt.Errorf("'projectName'")
		}
		prefix := valueString(nameRaw)
		startable, notice := projectStartable(task)
		if !startable {
			if notice == "" {
				notice = "项目尚未开放，暂不可学习"
			}
			c.log.Warningf("%s：%s，跳过", prefix, notice)
			continue
		}
		c.log.Infof("开始处理任务：%s", prefix)
		userProjectID := valueString(task["userProjectId"])
		if _, err := c.api.InitIndex(userProjectID); err != nil {
			if isBlocked(err) || !isNet(err) {
				return err
			}
			c.log.Warningf("初始化学习索引失败（网络异常）：%s", err.Error())
		}
		progress, err := c.getProgress(userProjectID, prefix, true)
		if err != nil {
			return err
		}
		progressData := map[string]any{}
		if jsonx.CodeOK(progress, true) {
			progressData = jsonx.Map(progress["data"])
		}
		for _, cat := range courseCategories {
			need := 0
			if v, ok := progressData[cat.need]; ok && hasValue(v) {
				need = jsonx.Int(v)
			}
			if need <= 0 {
				c.log.Infof("%s 无%s需求（%s=%d），跳过该类型", prefix, cat.label, cat.need, need)
				continue
			}
			mode, err := c.projectMode(userProjectID)
			if err != nil {
				return err
			}
			if mode != 1 {
				if err := c.studyFlat(task, cat, prefix, answers); err != nil {
					return err
				}
				continue
			}
			categories, err := c.api.ListCategory(userProjectID, cat.chooseType)
			if err != nil {
				if isBlocked(err) {
					return err
				}
				if isNet(err) {
					c.log.Errorf("获取 %s 分类失败（网络异常）：%s", cat.label, err.Error())
					continue
				}
				return err
			}
			if !jsonx.CodeOK(categories, true) {
				c.log.Errorf("获取 %s 分类失败：%s", cat.label, dump(categories))
				continue
			}
			rows, err := listOf(categories, "data")
			if err != nil {
				return err
			}
			for _, raw := range rows {
				category, ok := raw.(map[string]any)
				if !ok {
					return fmt.Errorf("'dict' object has no attribute 'get'")
				}
				categoryPrefix := fmt.Sprintf("%s %s/%s", cat.label, prefix, valueString(category["categoryName"]))
				if !c.studyForce {
					fin, fok := asFloat(category["finishedNum"])
					tot, tok := asFloat(category["totalNum"])
					if !fok || !tok {
						return fmt.Errorf("'>=' not supported between instances of '%T' and '%T'", category["finishedNum"], category["totalNum"])
					}
					if fin >= tot {
						continue
					}
				}
				courses, err := c.api.ListCourse(userProjectID, valueString(category["categoryCode"]), cat.chooseType)
				if err != nil {
					return err
				}
				courseRows, err := listOf(courses, "data")
				if err != nil {
					return err
				}
				for _, crow := range courseRows {
					courseItem, ok := crow.(map[string]any)
					if !ok {
						return fmt.Errorf("'dict' object has no attribute 'get'")
					}
					if !c.studyForce && jsonx.Int(getOr(courseItem, "finished", 0)) == 1 {
						continue
					}
					if err := c.learnCourse(courseItem, task, categoryPrefix, prefix, answers); err != nil {
						return err
					}
				}
			}
		}
		c.log.Infof("%s 课程处理结束", prefix)
		if err := c.checkProjectCourseDone(task, prefix); err != nil {
			return err
		}
	}
	return nil
}

func parseStudyTime(studyTime string) (int, int, error) {
	parts := strings.Split(studyTime, ",")
	if len(parts) < 1 || len(parts) > 2 {
		return 0, 0, fmt.Errorf("study_time 格式无效：需要 1 至 2 个非负整数，当前为 %q", studyTime)
	}
	values := make([]int, len(parts))
	for i, part := range parts {
		text := strings.TrimSpace(part)
		if !allDigits(text) {
			return 0, 0, fmt.Errorf("study_time 格式无效：需要 1 至 2 个非负整数，当前为 %q", studyTime)
		}
		n, err := strconv.Atoi(text)
		if err != nil {
			return 0, 0, fmt.Errorf("study_time 格式无效：需要 1 至 2 个非负整数，当前为 %q", studyTime)
		}
		values[i] = n
	}
	upper := 0
	if len(values) == 2 {
		upper = values[1]
	}
	return values[0], upper, nil
}

func (c *Client) projectMode(userProjectID string) (int, error) {
	simple, err := c.api.GetProjectSimple(userProjectID)
	if err != nil {
		if isBlocked(err) {
			return 0, err
		}
		if isNet(err) {
			c.log.Debugf("获取项目模式失败（网络异常）：%s", err.Error())
			return 1, nil
		}
		return 0, err
	}
	rawData, dataSet := simple["data"]
	if dataSet && rawData == nil {
		return 0, fmt.Errorf("'NoneType' object has no attribute 'get'")
	}
	data := jsonx.Map(rawData)
	if dataSet && rawData != nil && data == nil {
		return 0, fmt.Errorf("'%T' object has no attribute 'get'", rawData)
	}
	mode := 1
	if v, ok := data["projectMode"]; ok && hasValue(v) {
		mode = jsonx.Int(v)
		if mode == 0 {
			mode = 1
		}
	}
	return mode, nil
}

func (c *Client) checkProjectCourseDone(task map[string]any, prefix string) error {
	progress, err := c.getProgress(valueString(task["userProjectId"]), prefix, false)
	if err != nil {
		if isBlocked(err) || !isNet(err) {
			return err
		}
		c.log.Debugf("校验学习完成进度失败（网络异常）：%s", err.Error())
		return nil
	}
	if !jsonx.CodeOK(progress, true) {
		return nil
	}
	data := jsonx.Map(progress["data"])
	for _, cat := range courseCategories {
		need := 0
		if v, ok := data[cat.need]; ok && hasValue(v) {
			need = jsonx.Int(v)
		}
		finished := 0
		if v, ok := data[cat.done]; ok && hasValue(v) {
			finished = jsonx.Int(v)
		}
		if need > 0 && finished < need {
			c.log.Warningf("%s %s完成 %d/%d，未达到需求数，请检查是否漏学", prefix, cat.label, finished, need)
		}
	}
	return nil
}

func (c *Client) learnCourse(courseItem, task map[string]any, categoryPrefix, projectPrefix string, answers answerBank) error {
	coursePrefix := categoryPrefix + "/" + valueString(courseItem["resourceName"])
	progressBefore, err := c.getProgress(valueString(task["userProjectId"]), projectPrefix, false)
	if err != nil {
		if isBlocked(err) {
			return err
		}
		if isNet(err) {
			c.log.Warningf("%s：网络异常，跳过本门课程（%s）", coursePrefix, err.Error())
			return nil
		}
		return err
	}
	finishedBefore := 0.0
	if codeIs0(progressBefore) {
		d := jsonx.Map(progressBefore["data"])
		for _, cat := range courseCategories {
			finishedBefore += jsonx.Float(d[cat.done])
		}
	}
	ok, err := c.studyOneCourse(courseItem, task, categoryPrefix, projectPrefix, answers)
	if err != nil {
		if isBlocked(err) {
			return err
		}
		c.log.Warningf("%s：本门课程失败，跳过（%s）", coursePrefix, err.Error())
		return nil
	}
	if !ok {
		return nil
	}
	progressAfter, err := c.getProgress(valueString(task["userProjectId"]), projectPrefix, true)
	if err != nil {
		if isBlocked(err) {
			return err
		}
		if isNet(err) {
			c.log.Warningf("%s：网络异常，跳过本门课程（%s）", coursePrefix, err.Error())
			return nil
		}
		return err
	}
	if codeIs0(progressAfter) {
		d := jsonx.Map(progressAfter["data"])
		finishedAfter := jsonx.Float(d["requiredFinishedNum"]) + jsonx.Float(d["pushFinishedNum"]) + jsonx.Float(d["optionalFinishedNum"])
		if finishedAfter <= finishedBefore {
			c.log.Warningf("%s：完课成功但进度未更新，请手动检查", coursePrefix)
		}
	}
	return nil
}

func (c *Client) studyFlat(task map[string]any, cat courseCategory, projectPrefix string, answers answerBank) error {
	const pageSize = 12
	pageNo := 1
	var coursesAll []map[string]any
	for {
		res, err := c.api.ListFlatCourse(valueString(task["userProjectId"]), cat.chooseType, pageNo, pageSize)
		if err != nil {
			if isBlocked(err) {
				return err
			}
			if isNet(err) {
				c.log.Errorf("获取 %s 课程失败（网络异常）：%s", cat.label, err.Error())
				return nil
			}
			return err
		}
		if !jsonx.CodeOK(res, true) {
			c.log.Errorf("获取 %s 课程失败：%s", cat.label, dump(res))
			return nil
		}
		rawData, dataSet := res["data"]
		if dataSet && rawData == nil {
			return fmt.Errorf("'NoneType' object has no attribute 'get'")
		}
		data := jsonx.Map(rawData)
		if dataSet && rawData != nil && data == nil {
			return fmt.Errorf("'%T' object has no attribute 'get'", rawData)
		}
		if data == nil {
			data = map[string]any{}
		}
		var rows []any
		if raw, ok := data["paginateData"]; ok && hasValue(raw) {
			s, sok := raw.([]any)
			if !sok {
				return fmt.Errorf("'%T' object is not iterable", raw)
			}
			rows = s
		}
		for _, raw := range rows {
			item, ok := raw.(map[string]any)
			if !ok {
				return fmt.Errorf("'dict' object has no attribute 'get'")
			}
			coursesAll = append(coursesAll, item)
		}
		totalPages := 1
		if v, ok := data["totalPages"]; ok && hasValue(v) {
			totalPages = jsonx.Int(v)
			if totalPages == 0 {
				totalPages = 1
			}
		}
		if totalPages <= pageNo {
			break
		}
		pageNo++
	}
	for _, courseItem := range coursesAll {
		if !c.studyForce && jsonx.Int(getOr(courseItem, "finished", 0)) == 1 {
			continue
		}
		categoryName := valueString(courseItem["categoryName"])
		if !hasValue(courseItem["categoryName"]) {
			categoryName = cat.label
		}
		categoryPrefix := fmt.Sprintf("%s %s/%s", cat.label, projectPrefix, categoryName)
		if err := c.learnCourse(courseItem, task, categoryPrefix, projectPrefix, answers); err != nil {
			return err
		}
	}
	return nil
}

func (c *Client) studyOneCourse(courseItem, task map[string]any, categoryPrefix, projectPrefix string, answers answerBank) (bool, error) {
	coursePrefix := categoryPrefix + "/" + valueString(courseItem["resourceName"])
	if !c.studyForce && jsonx.Int(getOr(courseItem, "finished", 0)) == 1 {
		return true, nil
	}
	c.log.Infof("学习： %s", coursePrefix)
	studyRes, err := c.api.Study(valueString(courseItem["resourceId"]), valueString(task["userProjectId"]))
	if err != nil {
		return false, err
	}
	if !jsonx.CodeOK(studyRes, true) {
		msg := "课程暂时无法学习"
		if hasValue(studyRes["message"]) {
			msg = valueString(studyRes["message"])
		} else if hasValue(studyRes["msg"]) {
			msg = valueString(studyRes["msg"])
		}
		c.log.Warningf("%s：%s，跳过", coursePrefix, msg)
		return false, nil
	}
	studyStart := time.Now()

	courseURL, err := c.buildCourseURL(courseItem, task)
	if err != nil {
		return false, err
	}
	c.log.Infof("%s：%s", coursePrefix, strings.SplitN(courseURL, "?", 2)[0])
	courseKind := courseURLKind(courseURL)
	if courseKind == courseKindExternal {
		c.log.Warningf("%s：外部课程链接，跳过本门课程", coursePrefix)
		return false, nil
	}
	if courseKind == courseKindWkzy || courseKind == courseKindVideo {
		if _, _, ok := api.WkzyFinishParams(courseURL); !ok {
			c.log.Warningf("%s：微课链接缺少 userid 或 jiaoxuejihuaid，跳过本门课程", coursePrefix)
			return false, nil
		}
	}
	parsed, err := url.Parse(courseURL)
	if err != nil {
		return false, err
	}
	query := parsed.Query()
	sourceStr := course.SourceStr(query)
	isLyra := firstDiffers(query, "weiban", "weiban") && firstIs(query, "lyra", "lyra")
	if !isLyra && !hasValue(courseItem["userCourseId"]) {
		uid := query.Get("userCourseId")
		if uid != "" {
			courseItem["userCourseId"] = uid
		} else {
			c.log.Warningf("%s：未获取到学习记录（userCourseId 为空），跳过", coursePrefix)
			return false, nil
		}
	}

	courseCode := courseCodeFrom(courseURL)
	var info itemInfo
	if courseCode != "" {
		info, err = c.parseItemJS(courseCode, courseURL)
		if err != nil {
			return false, err
		}
	}
	if c.videoSpeed > 0 && info.hasVideo && info.videoDuration == 0 {
		c.log.Warningf("%s：视频时长未知，跳过本门课程", coursePrefix)
		return false, nil
	}

	nonstr := info.nonstr
	totalStep := info.totalStep
	totalSource := info.totalSource
	usesApinext := info.usesApinext
	apinextNo := newUUID()
	var uniqueNo string
	if usesApinext {
		uniqueNo = apinextNo
	}

	var questionData map[string]any
	if info.loadsQuestions {
		questionData, err = c.api.ListQuestion(valueString(courseItem["resourceId"]))
		if err != nil {
			return false, err
		}
		if !jsonx.CodeOK(questionData, true) {
			return false, fmt.Errorf("获取课程题目失败，无法确定学习路径")
		}
	}
	questions := map[string]any{}
	if jsonx.CodeOK(questionData, true) {
		if d := jsonx.Map(questionData["data"]); d != nil {
			questions = d
		}
	}
	branchWith := hasValue(questions["examQuestionList"])
	steps := info.dynamicWithout
	if branchWith {
		steps = info.dynamicWith
	}
	if usesApinext && info.hasDynamic && !steps.ok {
		return false, fmt.Errorf("课程轨迹路径未能完整解析，跳过本门课程，不使用页数推测")
	}
	var finishStep *int
	questionTrace, afterTrace := info.questionTrace, info.afterTrace
	if !info.singlePageStudy && steps.ok {
		totalStep = steps.middle
		fs := steps.finish
		finishStep = &fs
		if branchWith && questionTrace != 0 {
			adjustment := (len(jsonx.Slice(questions["examQuestionList"])) - 2) * questionTrace
			totalStep += adjustment
			fs += adjustment
			finishStep = &fs
		}
		totalSource = "题目响应路径"
		c.log.Infof("按题目响应选择翻页路径：中间步骤 %d，完成 step=%d", totalStep, *finishStep)
	}
	if !usesApinext && !info.singlePageStudy && !info.hasVideo && totalStep == 0 {
		c.log.Info("未识别到课程步骤结构，按学习时长等待后尝试完课")
	}

	traceEnabled := (usesApinext || c.jupiterFallback) && firstIs(query, "weiban", "weiban")
	sendTrace := func(total, finish, start int) error {
		var fs *int
		if finish == 1 {
			fs = finishStep
		}
		_, err := c.handleApinext(valueString(courseItem["userCourseId"]), valueString(courseItem["resourceId"]), valueString(task["userProjectId"]), nonstr, total, apinextNo, finish, fs, start)
		return err
	}

	timing := info.completion
	if branchWith {
		if info.completionWith.ok {
			timing = info.completionWith
		}
	} else if info.completionWithout.ok {
		timing = info.completionWithout
	}
	if traceEnabled && totalStep != 0 && !info.singlePageStudy && info.hasCompletion && !timing.ok {
		return false, fmt.Errorf("课程完课顺序未能完整解析，跳过本门课程")
	}
	examQuestions := jsonx.Slice(questions["examQuestionList"])
	deferred := 0
	if len(examQuestions) > 0 {
		deferred = len(examQuestions)*questionTrace + afterTrace
	}
	if totalStep != 0 && traceEnabled {
		c.log.Infof("total_step=%d (%s)", totalStep, totalSource)
		if !usesApinext {
			c.log.Info("  课程未加载 apicenext.js，补充翻页轨迹上报")
		}
		if err := sendTrace(totalStep-deferred, 2, 1); err != nil {
			return false, err
		}
	}

	if jsonx.CodeOK(questionData, true) {
		groups := []struct {
			list  []any
			label string
			save  func(string, string, string, string) (map[string]any, error)
		}{
			{jsonx.Slice(questions["viewpointQuestionList"]), "观点题", c.api.SaveQuestion},
			{jsonx.Slice(questions["examQuestionList"]), "课后习题", c.api.SaveExamQuestion},
		}
		for _, g := range groups {
			if len(g.list) == 0 {
				continue
			}
			c.log.Infof("  %s %d 道", g.label, len(g.list))
			for i, raw := range g.list {
				q, ok := raw.(map[string]any)
				if !ok {
					return false, fmt.Errorf("'dict' object has no attribute 'get'")
				}
				if _, err := c.answerQuestion(q, answers, valueString(courseItem["resourceId"]), g.save, sourceStr); err != nil {
					return false, err
				}
				c.log.Infof("    %d/%d 已完成", i+1, len(g.list))
				if g.label == "课后习题" && questionTrace != 0 && traceEnabled {
					begin := totalStep - deferred + i*questionTrace + 1
					if err := sendTrace(begin+questionTrace-1, 2, begin); err != nil {
						return false, err
					}
				}
				time.Sleep(500 * time.Millisecond)
			}
		}
	} else if len(questionData) > 0 {
		c.log.Infof("  list_question: code=%s", valueString(questionData["code"]))
	}
	if info.hasExam && !hasValue(questions["examQuestionList"]) {
		c.log.Info("  检测到题目标记但 list_question 无课后习题，可能为内联题目")
	}
	if len(examQuestions) > 0 && afterTrace != 0 && traceEnabled {
		if err := sendTrace(totalStep, 2, totalStep-afterTrace+1); err != nil {
			return false, err
		}
	}

	elapsed := time.Since(studyStart).Seconds()
	roll, err := randUpTo(c.studyUpper)
	if err != nil {
		return false, err
	}
	baseSeconds := float64(c.studyBase + roll)
	studySeconds := studySecondsFor(info, c.studyBase, roll)
	if studySeconds > baseSeconds {
		c.log.Infof("按单页学习时长等待 %s", formatDuration(studySeconds))
	}
	videoDuration := info.videoDuration
	if c.videoSpeed > 0 && videoDuration > 0 {
		videoNeed := videoDuration / c.videoSpeed
		if videoNeed > studySeconds {
			c.log.Infof("视频课程按 %s 倍速对齐：等待 %s（视频时长 %s）",
				strconvFormatG(c.videoSpeed), formatDuration(videoNeed), formatDuration(videoDuration))
			studySeconds = videoNeed
		}
	}
	remaining := studySeconds - elapsed
	if remaining > 0 {
		c.log.Infof("等待学习时长 %s (已用 %s/%s)", formatDuration(remaining), formatDuration(elapsed), formatDuration(studySeconds))
		if c.videoSpeed > 0 && videoDuration > 0 {
			deadline := time.Now().Add(time.Duration(remaining * float64(time.Second)))
			for remaining > 0 {
				step := remaining
				if step > 30 {
					step = 30
				}
				time.Sleep(time.Duration(step * float64(time.Second)))
				remaining = deadline.Sub(time.Now()).Seconds()
				if remaining < 0 {
					remaining = 0
				}
				if remaining > 0 {
					c.log.Infof("视频剩余 %s", formatDuration(remaining))
				}
			}
		} else if err := sleepSec(remaining); err != nil {
			return false, err
		}
	}

	finishFirst, finishDelay := false, 0.0
	if timing.ok {
		finishFirst, finishDelay = timing.finishFirst, timing.delay
	}
	res := map[string]any{}
	if finishFirst {
		res, err = c.finishCourse(courseItem, task, query, courseURL, uniqueNo)
		if err != nil {
			return false, err
		}
		if !jsonx.CodeOK(res, false) {
			c.log.Errorf("%s 完成失败，本次跳过并继续后续课程：%s", coursePrefix, dump(res))
			return false, nil
		}
	}
	if totalStep != 0 && traceEnabled {
		if err := sendTrace(totalStep, 1, 1); err != nil {
			return false, err
		}
	}
	if info.traceAfterFinish && totalStep != 0 && traceEnabled {
		if err := sendTrace(totalStep+2, 2, totalStep+2); err != nil {
			return false, err
		}
	}
	if !finishFirst {
		if finishDelay != 0 {
			if err := sleepSec(finishDelay); err != nil {
				return false, err
			}
		}
		res, err = c.finishCourse(courseItem, task, query, courseURL, uniqueNo)
		if err != nil {
			return false, err
		}
	}
	if !jsonx.CodeOK(res, false) {
		c.log.Errorf("%s 完成失败，本次跳过并继续后续课程：%s", coursePrefix, dump(res))
		return false, nil
	}
	if firstIs(query, "csComm", "true") && firstIs(query, "weiban", "weiban") {
		loads := []struct {
			label string
			fn    func() (map[string]any, error)
		}{
			{"相邻课程", func() (map[string]any, error) {
				return c.api.GetCourseNeighbors(valueString(courseItem["userCourseId"]))
			}},
			{"课程评分", func() (map[string]any, error) {
				return c.api.GetCourseRating(valueString(courseItem["resourceId"]))
			}},
		}
		for _, load := range loads {
			resp, err := load.fn()
			if err != nil {
				return false, err
			}
			if !jsonx.CodeOK(resp, true) {
				return false, fmt.Errorf("完课评价页%s读取失败，跳过本门课程", load.label)
			}
		}
	}
	c.log.Successf("%s 完成", coursePrefix)
	return true, nil
}

func (c *Client) finishCourse(courseItem, task map[string]any, query url.Values, courseURL, uniqueNo string) (map[string]any, error) {
	kind := courseURLKind(courseURL)
	if kind == courseKindWkzy || kind == courseKindVideo {
		res, err := c.api.FinishWkzy(courseURL)
		if err != nil {
			return nil, err
		}
		if strings.EqualFold(jsonx.String(getOr(res, "msg", "")), "ok") {
			return map[string]any{"code": "0", "msg": "ok", "data": res}, nil
		}
		return map[string]any{"code": "-1", "msg": "wkzy 完课失败", "data": res}, nil
	}
	referer := "https://mcwk.mycourse.cn/"
	courseType := "weiban"
	token := ""
	if firstDiffers(query, "weiban", "weiban") {
		if firstIs(query, "lyra", "lyra") {
			activity, _ := firstQuery(query, "userActivityId")
			return c.api.FinishLyra(activity, uniqueNo)
		}
		return c.api.FinishByToken(valueString(courseItem["userCourseId"]), "", "open", uniqueNo, referer)
	}
	if firstIs(query, "source", "moon") {
		courseType = "moon"
	}
	if firstIs(query, "csCapt", "true") {
		randstr, ticket, err := c.remote.Course(jsonx.String(c.api.User["userId"]), jsonx.String(c.api.User["token"]), c.tenantCode)
		if err != nil {
			if isBlocked(err) {
				return nil, err
			}
			c.log.Errorf("课程验证码处理异常: %s", err.Error())
			return map[string]any{"code": "-1"}, nil
		}
		checkRes, err := c.api.CourseCheck(
			valueString(courseItem["userCourseId"]),
			valueString(task["userProjectId"]),
			valueString(courseItem["resourceId"]),
			randstr,
			ticket,
		)
		if err != nil {
			return nil, err
		}
		if !jsonx.CodeOK(checkRes, true) && hasValue(checkRes["code"]) {
			c.log.Errorf("课程验证码校验失败：%s", dump(checkRes))
			return checkRes, nil
		}
		token = jsonx.String(getOr(checkRes, "data", ""))
		if token == "" {
			c.log.Errorf("课程验证码校验失败：%s", dump(checkRes))
			return checkRes, nil
		}
		c.log.Success("课程验证码校验通过")
		courseType = "weiban"
	}
	return c.api.FinishByToken(valueString(courseItem["userCourseId"]), token, courseType, uniqueNo, referer)
}

func (c *Client) buildCourseURL(courseItem, task map[string]any) (string, error) {
	res, err := c.api.GetCourseUrl(valueString(courseItem["resourceId"]), valueString(task["userProjectId"]))
	if err != nil {
		return "", err
	}
	raw, ok := res["data"].(string)
	if !ok {
		return "", fmt.Errorf("'data'")
	}
	source := 1
	if v, ok := courseItem["source"]; ok {
		source = jsonx.Int(v)
	}
	if source == 2 && !isMcwkCourseURL(raw) {
		return raw, nil
	}
	return mergeCourseQuery(raw, task, courseItem, c.api.User)
}

func isMcwkCourseURL(raw string) bool {
	parts, err := url.Parse(raw)
	if err != nil {
		return false
	}
	return parts.Hostname() == "mcwk.mycourse.cn" && strings.HasPrefix(parts.Path, "/course/")
}

func mergeCourseQuery(raw string, task, courseItem, user map[string]any) (string, error) {
	parts, err := url.Parse(raw)
	if err != nil {
		return "", err
	}
	projectType := ""
	if v, ok := task["projectType"]; ok && hasValue(v) {
		projectType = valueString(v)
	} else {
		cat := any(3)
		if v, ok := task["projectCategory"]; ok {
			cat = v
		}
		projectType = projectKind(cat)
	}
	userName := ""
	if v, ok := user["userName"]; ok {
		userName = valueString(v)
	} else if v, ok := user["realName"]; ok {
		userName = valueString(v)
	}
	link := ""
	if v, ok := courseItem["praiseNum"]; ok {
		link = valueString(v)
	}
	ordered := [][2]string{
		{"userProjectId", valueString(task["userProjectId"])},
		{"userId", valueString(user["userId"])},
		{"courseId", valueString(courseItem["resourceId"])},
		{"userName", userName},
		{"projectType", projectType},
		{"projectId", valueString(getOr(task, "projectId", "undefined"))},
		{"protocol", "true"},
		{"link", link},
		{"weiban", "weiban"},
		{"certificateId", "undefined"},
		{"userActivityState", "undefined"},
		{"step", "undefined"},
		{"index", "undefined"},
		{"viewStep", "undefined"},
	}
	existing := parts.Query()
	if vs := existing["lyra"]; len(vs) > 0 && vs[0] == "lyra" {
		filtered := make([][2]string, 0, len(ordered))
		for _, pair := range ordered {
			if pair[0] != "weiban" {
				filtered = append(filtered, pair)
			}
		}
		ordered = filtered
	}
	var extra []string
	for _, pair := range ordered {
		if _, found := existing[pair[0]]; found {
			continue
		}
		extra = append(extra, url.QueryEscape(pair[0])+"="+url.QueryEscape(pair[1]))
	}
	joined := strings.Join(extra, "&")
	switch {
	case parts.RawQuery != "" && joined != "":
		parts.RawQuery = parts.RawQuery + "&" + joined
	case joined != "":
		parts.RawQuery = joined
	}
	return parts.String(), nil
}

func projectKind(category any) string {
	switch jsonx.Int(category) {
	case 1:
		return "pre"
	case 2:
		return "normal"
	case 3:
		return "special"
	case 4:
		return "military"
	case 9:
		return "lab"
	default:
		return ""
	}
}

func firstQuery(q url.Values, key string) (string, bool) {
	vs, ok := q[key]
	if !ok || len(vs) == 0 {
		return "", false
	}
	return vs[0], true
}

func firstIs(q url.Values, key, want string) bool {
	v, ok := firstQuery(q, key)
	return ok && v == want
}

func firstDiffers(q url.Values, key, want string) bool {
	v, ok := firstQuery(q, key)
	if !ok {
		return true
	}
	return v != want
}

const (
	courseKindUnknown  = ""
	courseKindMcwk     = "mcwk"
	courseKindWkzy     = "wkzy"
	courseKindVideo    = "video"
	courseKindExternal = "external"
)

var (
	wkzyCoursePathRe = regexp.MustCompile(`^/9080/[0-9A-Fa-f]{32}/[^/]+\.html$`)
	hex32Re          = regexp.MustCompile(`^[0-9A-Fa-f]{32}$`)
)

func isMycourseHost(host string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	return h == "mycourse.cn" || strings.HasSuffix(h, ".mycourse.cn")
}

func courseURLKind(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return courseKindUnknown
	}
	if !isMycourseHost(u.Hostname()) {
		return courseKindExternal
	}
	p := u.EscapedPath()
	switch {
	case wkzyCoursePathRe.MatchString(p):
		return courseKindWkzy
	case p == "/video/videoPlayer.html":
		return courseKindVideo
	case strings.HasPrefix(p, "/course/") && (strings.HasSuffix(p, ".html") || strings.HasSuffix(p, "/")):
		return courseKindMcwk
	default:
		return courseKindUnknown
	}
}

func courseCodeFrom(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return ""
	}
	if u.Path == "/video/videoPlayer.html" {
		if v := queryFold(raw, "videoURL"); v != "" {
			if stem := videoStem(v); stem != "" {
				return stem
			}
		}
		return "videoPlayer"
	}
	segments := strings.Split(strings.Trim(strings.TrimSuffix(u.Path, "/"), "/"), "/")
	if len(segments) == 3 && segments[0] == "9080" && hex32Re.MatchString(segments[1]) && strings.HasSuffix(segments[2], ".html") {
		return strings.TrimSuffix(segments[2], ".html")
	}
	if len(segments) >= 2 && segments[0] == "course" {
		last := segments[len(segments)-1]
		if strings.HasSuffix(last, ".html") {
			stem := strings.TrimSuffix(last, ".html")
			if strings.EqualFold(stem, "index") && len(segments) >= 3 {
				return segments[len(segments)-2]
			}
			return stem
		}
		return last
	}
	return ""
}

func strconvFormatG(v float64) string {
	return fmt.Sprintf("%g", v)
}

const singlePageStudyFloorSeconds = 120

func studySecondsFor(info itemInfo, base, roll int) float64 {
	seconds := float64(base + roll)
	if info.singlePageStudy && !info.usesApinext {
		if floor := float64(singlePageStudyFloorSeconds + roll); seconds < floor {
			seconds = floor
		}
	}
	return seconds
}
