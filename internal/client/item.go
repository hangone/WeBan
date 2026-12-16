package client

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	stdhtml "html"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/hangone/WeBan/internal/course"
	"github.com/hangone/WeBan/internal/jsonx"
)

type timingChoice struct {
	finishFirst bool
	delay       float64
	ok          bool
}

type stepChoice struct {
	middle int
	finish int
	ok     bool
}

type itemInfo struct {
	usesApinext       bool
	singlePageStudy   bool
	nonstr            map[int]string
	hasExam           bool
	loadsQuestions    bool
	totalStep         int
	totalSource       string
	hasVideo          bool
	videoDuration     float64
	completion        timingChoice
	completionWith    timingChoice
	completionWithout timingChoice
	hasCompletion     bool
	questionTrace     int
	afterTrace        int
	traceAfterFinish  bool
	dynamicWith       stepChoice
	dynamicWithout    stepChoice
	hasDynamic        bool
}

var (
	htmlCommentRe      = regexp.MustCompile(`(?s)<!--.*?-->`)
	scriptSrcRe        = regexp.MustCompile(`<script\b[^>]*\bsrc=["']([^"']+)["']`)
	inlineScriptRe     = regexp.MustCompile(`(?s)<script\b[^>]*>(.*?)</script>`)
	getQuestionsRe     = regexp.MustCompile(`getQuestions\s*\(`)
	traceAfterFinishRe = regexp.MustCompile(`\$\(["']\.page-end["']\)\.hasClass\(["']page-active["']\)\?[\s\S]{0,220}?callApinext\(["']next["']\s*,\s*2`)
	canvasTagRe        = regexp.MustCompile(`(?i)<canvas\b`)
	videoTagRe         = regexp.MustCompile(`(?i)<video\b`)
	videoBlockRe       = regexp.MustCompile(`(?s)<video\b[^>]*>(.*?)</video>`)
	sourceSrcRe        = regexp.MustCompile(`<source\b[^>]*\bsrc=["']([^"']+)["']`)
	videoSrcRe         = regexp.MustCompile(`<video\b[^>]*\bsrc=["']([^"']+)["']`)
	mediaSrcRe         = regexp.MustCompile(`<(?:video|source)\b[^>]*\bsrc=["']([^"']+\.(?:mp4|m3u8)(?:\?[^"']*)?)["']`)
	scriptMediaRe      = regexp.MustCompile(`["']([^"'\s<>]+\.(?:mp4|m3u8)(?:\?[^"'\s<>]*)?)["']`)
	finishWxCallRe     = regexp.MustCompile(`\bfinishWxCourse\s*\(\s*\)`)
	finishWxDeclRe     = regexp.MustCompile(`\bfunction\s+finishWxCourse\s*\([^)]*\)\s*\{|\bfinishWxCourse\s*=\s*function\s*\([^)]*\)\s*\{`)
	iframeTagRe        = regexp.MustCompile(`(?is)<iframe\b[^>]*>`)
	iframeSrcRe        = regexp.MustCompile(`(?i)\bsrc\s*=\s*["']([^"']+)["']`)
	videoIframeRe      = regexp.MustCompile(`(?i)\bvideo_iframe\b|/video/videoPlayer\.html`)
	documentContentRe  = regexp.MustCompile(`(?i)<(?:article|h[1-6]|p)\b|class=["'][^"']*\b(?:page-container|article-scroll-container)\b|id=["']backBtn["']|class=["'][^"']*\bback(?:-list|-btn)?\b`)
	backControlRe      = regexp.MustCompile(`(?i)class=["'][^"']*\bback(?:-list|-btn)?\b|id=["']backBtn["']`)
)

var publicScriptNames = map[string]struct{}{
	"wx.js":                  {},
	"sdk.js":                 {},
	"videoPageWx.js":         {},
	"video-play-loader.js":   {},
	"video-play-unlodaer.js": {},
	"animate-canvas.js":      {},
	"animate.public.js":      {},
}

func (c *Client) parseItemJS(courseCode, courseURL string) (itemInfo, error) {
	info := itemInfo{nonstr: map[int]string{}}
	htmlURL := courseHTMLURL(courseCode, courseURL)
	html, err := course.FetchText(fetcher{c.api}, htmlURL, courseURL)
	if err != nil {
		return itemInfo{}, wrapParseErr(err)
	}
	html = htmlCommentRe.ReplaceAllString(html, "")
	var scriptURLs []string
	seen := map[string]struct{}{}
	for _, m := range scriptSrcRe.FindAllStringSubmatch(html, -1) {
		abs := joinURL(htmlURL, m[1])
		if _, ok := seen[abs]; ok {
			continue
		}
		seen[abs] = struct{}{}
		scriptURLs = append(scriptURLs, abs)
	}
	var inlines []string
	for _, m := range inlineScriptRe.FindAllStringSubmatch(html, -1) {
		inlines = append(inlines, m[1])
	}
	parts := []string{strings.Join(inlines, "\n")}
	coursePath := pathDir(urlPath(htmlURL))
	for _, scriptURL := range scriptURLs {
		if !shouldLoadScript(scriptURL, coursePath) {
			continue
		}
		body, err := course.FetchText(fetcher{c.api}, scriptURL, htmlURL)
		if err != nil {
			return itemInfo{}, wrapParseErr(err)
		}
		parts = append(parts, body)
	}
	script := course.StripJSComments(strings.Join(parts, "\n"))
	timingScript := finishWxDeclRe.ReplaceAllString(script, "")
	html, err = course.ExpandCoursePages(html, script)
	if err != nil {
		return itemInfo{}, wrapParseErr(err)
	}
	info.hasExam = course.CheckExam(script)
	info.loadsQuestions = getQuestionsRe.MatchString(script)
	yes, no := true, false
	info.completion = timingFrom(course.CompletionTiming(timingScript, nil))
	info.completionWith = timingFrom(course.CompletionTiming(timingScript, &yes))
	info.completionWithout = timingFrom(course.CompletionTiming(timingScript, &no))
	info.hasCompletion = finishWxCallRe.MatchString(timingScript)
	info.nonstr = course.ExtractMap(script)
	per, after, err := course.QuestionTraceFlow(html, script)
	if err != nil {
		return itemInfo{}, wrapParseErr(err)
	}
	info.questionTrace = per
	info.afterTrace = after
	info.traceAfterFinish = traceAfterFinishRe.MatchString(script)
	wm, wf, wok, err := course.DynamicCourseSteps(html, script, true, 2)
	if err != nil {
		return itemInfo{}, wrapParseErr(err)
	}
	nm, nf, nok, err := course.DynamicCourseSteps(html, script, false, 2)
	if err != nil {
		return itemInfo{}, wrapParseErr(err)
	}
	info.dynamicWith = stepChoice{middle: wm, finish: wf, ok: wok}
	info.dynamicWithout = stepChoice{middle: nm, finish: nf, ok: nok}
	info.hasDynamic = true

	videoMatch := ""
	if m := videoBlockRe.FindStringSubmatch(html); m != nil {
		clean := htmlCommentRe.ReplaceAllString(m[1], "")
		if s := sourceSrcRe.FindStringSubmatch(clean); s != nil {
			videoMatch = s[1]
		}
	}
	if videoMatch == "" {
		if s := videoSrcRe.FindStringSubmatch(html); s != nil {
			videoMatch = s[1]
		}
	}
	var videoURLs []string
	for _, m := range mediaSrcRe.FindAllStringSubmatch(html, -1) {
		videoURLs = append(videoURLs, joinURL(htmlURL, m[1]))
	}
	if videoMatch != "" {
		videoURLs = append(videoURLs, joinURL(htmlURL, videoMatch))
	}
	for _, m := range scriptMediaRe.FindAllStringSubmatch(script, -1) {
		videoURLs = append(videoURLs, joinURL(htmlURL, m[1]))
	}
	if v := queryFold(courseURL, "videoURL"); v != "" {
		videoURLs = append(videoURLs, joinURL(htmlURL, v))
	}
	iframeVideos, iframeFound := extractIframeVideos(html, htmlURL)
	videoURLs = append(videoURLs, iframeVideos...)
	var groups []string
	mirrors := map[string][]string{}
	for _, videoURL := range videoURLs {
		name := videoStem(videoURL)
		list := mirrors[name]
		found := false
		for _, old := range list {
			if old == videoURL {
				found = true
				break
			}
		}
		if found {
			continue
		}
		if list == nil {
			groups = append(groups, name)
		}
		mirrors[name] = append(mirrors[name], videoURL)
	}
	if len(groups) > 0 || iframeFound || videoTagRe.MatchString(html) {
		info.hasVideo = true
	}
	var durations []float64
	for _, name := range groups {
		videoDuration := 0.0
		for _, mirrorURL := range mirrors[name] {
			videoDuration = course.FetchVideoDuration(fetcher{c.api}, mirrorURL)
			if videoDuration > 0 {
				break
			}
		}
		durations = append(durations, videoDuration)
	}
	if len(durations) > 0 {
		okAll := true
		sum := 0.0
		for _, d := range durations {
			if d == 0 {
				okAll = false
			}
			sum += d
		}
		if !okAll {
			tail := "，本次不按视频时长等待"
			if c.videoSpeed > 0 {
				tail = "，跳过本门课程"
			}
			c.log.Warning("视频课程，视频时长获取失败（所有 CDN 镜像均不可用）" + tail)
			c.log.Info("视频课程，视频时长 未知")
		} else {
			info.videoDuration = sum
			c.log.Infof("视频课程，视频时长 %s", formatDuration(sum))
		}
	}

	for _, scriptURL := range scriptURLs {
		if strings.Contains(urlPath(scriptURL), "apicenext.js") {
			info.usesApinext = true
			info.totalSource = "课程事件路径"
			return info, nil
		}
	}
	nav, _ := course.CountNavPages(html)
	if kind := singlePageCourseKind(html, script, nav, info.hasVideo); kind != "" {
		info.singlePageStudy = true
		info.totalSource = kind
		c.log.Infof("%s课，无翻页步骤，按单页学习时长等待", kind)
	} else if nav != 0 {
		info.totalStep = nav
		info.totalSource = fmt.Sprintf("html nav=%d", nav)
	}
	return info, nil
}

func singlePageCourseKind(html, script string, nav int, hasVideo bool) string {
	if hasVideo || videoTagRe.MatchString(html) || hasVideoIframe(html) {
		return ""
	}
	if isInlineQuestionCourse(html, script, nav) {
		return "内联选择题"
	}
	if nav > 1 {
		return ""
	}
	switch {
	case isArticleScrollCourse(html, script, nav):
		return "单页图文"
	case isSinglePageDocument(html, script, nav, hasVideo):
		return "单页文档"
	case isCanvasAnimation(html, script, nav):
		return "Canvas 动画"
	default:
		return ""
	}
}

func isArticleScrollCourse(html, script string, nav int) bool {
	return nav <= 1 &&
		strings.Contains(html, "article-scroll-container") &&
		strings.Contains(html, "btn-next-end") &&
		hasFinishCall(script)
}

func isSinglePageDocument(html, script string, nav int, hasVideo bool) bool {
	return nav <= 1 &&
		!hasVideo &&
		!videoTagRe.MatchString(html) &&
		!hasVideoIframe(html) &&
		!canvasTagRe.MatchString(html) &&
		!hasInlineQuestionMarkers(html, script) &&
		hasDocumentBody(html) &&
		hasFinishCall(script)
}

func isCanvasAnimation(html, script string, nav int) bool {
	return nav <= 1 &&
		canvasTagRe.MatchString(html) &&
		(strings.Contains(script, "createjs.Ticker") || strings.Contains(script, "createjs.Stage") || strings.Contains(script, "easeljs")) &&
		hasFinishCall(script)
}

func isInlineQuestionCourse(html, script string, _ int) bool {
	return hasInlineQuestionMarkers(html, script) &&
		hasFinishCall(script)
}

func hasInlineQuestionMarkers(html, script string) bool {
	for _, marker := range []string{"page-aq", "btn-aq", "btn-at", "btn-af"} {
		if strings.Contains(html, marker) || strings.Contains(script, marker) {
			return true
		}
	}
	return false
}

func hasDocumentBody(html string) bool {
	return documentContentRe.MatchString(html) || backControlRe.MatchString(html)
}

func hasFinishCall(script string) bool {
	return finishWxCallRe.MatchString(finishWxDeclRe.ReplaceAllString(script, ""))
}

func hasVideoIframe(html string) bool {
	for _, tag := range iframeTagRe.FindAllString(html, -1) {
		if videoIframeRe.MatchString(tag) {
			return true
		}
	}
	return false
}

func extractIframeVideos(html, htmlURL string) ([]string, bool) {
	var videos []string
	found := false
	for _, tag := range iframeTagRe.FindAllString(html, -1) {
		if !videoIframeRe.MatchString(tag) {
			continue
		}
		found = true
		m := iframeSrcRe.FindStringSubmatch(tag)
		if m == nil {
			continue
		}
		iframeURL := joinURL(htmlURL, stdhtml.UnescapeString(m[1]))
		videoURL := queryFold(iframeURL, "videoURL")
		if videoURL == "" {
			continue
		}
		videos = append(videos, joinURL(iframeURL, videoURL))
	}
	return videos, found
}

func shouldLoadScript(scriptURL, coursePath string) bool {
	p := urlPath(scriptURL)
	u, err := url.Parse(scriptURL)
	if err != nil || !isMycourseHost(u.Hostname()) {
		return false
	}
	if strings.HasPrefix(p, coursePath) {
		return true
	}
	if !strings.HasPrefix(p, "/js/") {
		return false
	}
	_, ok := publicScriptNames[urlBase(p)]
	return ok
}

func urlBase(p string) string {
	if i := strings.LastIndex(p, "/"); i >= 0 {
		return p[i+1:]
	}
	return p
}

func queryFold(rawURL, name string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	for k, vs := range u.Query() {
		if strings.EqualFold(k, name) && len(vs) > 0 {
			return vs[len(vs)-1]
		}
	}
	return ""
}

func timingFrom(finishFirst bool, delay float64, ok bool) timingChoice {
	return timingChoice{finishFirst: finishFirst, delay: delay, ok: ok}
}

func courseHTMLURL(courseCode, courseURL string) string {
	if courseURL != "" {
		if i := strings.Index(courseURL, "#"); i >= 0 {
			courseURL = courseURL[:i]
		}
		if courseCodeFrom(courseURL) != "" {
			return courseURL
		}
	}
	return "https://mcwk.mycourse.cn/course/" + courseCode + "/" + courseCode + ".html"
}

func joinURL(base, ref string) string {
	b, err := url.Parse(base)
	if err != nil {
		return ref
	}
	r, err := url.Parse(ref)
	if err != nil {
		return ref
	}
	return b.ResolveReference(r).String()
}

func urlPath(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	if p := u.EscapedPath(); p != "" {
		return p
	}
	return u.Path
}

func pathDir(p string) string {
	i := strings.LastIndex(p, "/")
	if i < 0 {
		return p + "/"
	}
	return p[:i+1]
}

func videoStem(raw string) string {
	name := urlPath(raw)
	if i := strings.LastIndex(name, "/"); i >= 0 {
		name = name[i+1:]
	}
	if i := strings.LastIndex(name, "."); i >= 0 {
		name = name[:i]
	}
	return name
}

func wrapParseErr(err error) error {
	if err == nil || isBlocked(err) || strings.Contains(err.Error(), "跳过本门课程") {
		return err
	}
	return fmt.Errorf("课程资源或脚本解析失败（%s），跳过本门课程", excName(err))
}

func excName(err error) string {
	if errors.Is(err, context.DeadlineExceeded) {
		return "Timeout"
	}
	var ne net.Error
	if errors.As(err, &ne) {
		if ne.Timeout() {
			return "Timeout"
		}
		return "ConnectionError"
	}
	if strings.Contains(err.Error(), "is not in list") {
		return "ValueError"
	}
	return "Exception"
}

func newUUID() string {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 10)
	}
	buf[6] = (buf[6] & 0x0f) | 0x40
	buf[8] = (buf[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", buf[0:4], buf[4:6], buf[6:8], buf[8:10], buf[10:])
}

// apinextInterval 是相邻 apinext 请求的发送间隔，按每秒一次上报。
const apinextInterval = time.Second

func (c *Client) handleApinext(userCourseID, courseID, userProjectID string, nonstr map[int]string, total int, uniqueNo string, finish int, finishStep *int, start int) (string, error) {
	if uniqueNo == "" {
		uniqueNo = newUUID()
	}
	if total == 0 {
		return uniqueNo, nil
	}
	send := func(step, finishN int, label string) error {
		nonstrVal := ""
		if nonstr != nil {
			nonstrVal = nonstr[step]
		}
		resp, err := c.api.Apinext(userCourseID, courseID, userProjectID, step, finishN, nonstrVal, uniqueNo)
		if err != nil {
			return err
		}
		if !apinextResponseOK(resp) {
			return fmt.Errorf("apinext [%s] 返回失败，跳过本门课程", label)
		}
		c.log.Infof("apinext [%s] finish=%d 已发送", label, finishN)
		return nil
	}
	if finish == 2 {
		c.log.Infof("apinext 发送中间步骤，共 %d 步", total)
		for step := start; step <= total; step++ {
			if err := sleepSec(apinextInterval.Seconds()); err != nil {
				return "", err
			}
			if err := send(step, 2, fmt.Sprintf("%d/%d", step, total)); err != nil {
				return "", err
			}
		}
		return uniqueNo, nil
	}
	step := total + 1
	if finishStep != nil {
		step = *finishStep
	}
	if step <= total {
		return uniqueNo, nil
	}
	if err := sleepSec(apinextInterval.Seconds()); err != nil {
		return "", err
	}
	if err := send(step, 1, fmt.Sprintf("完成标记 step=%d", step)); err != nil {
		return "", err
	}
	return uniqueNo, nil
}

func apinextResponseOK(resp map[string]any) bool {
	if resp == nil {
		return false
	}
	if v, ok := resp["success"]; ok && !jsonx.Bool(v) {
		return false
	}
	if v, ok := resp["code"]; ok && v != nil {
		if !jsonx.CodeOK(map[string]any{"code": v}, true) {
			return false
		}
	}
	return true
}

func (c *Client) answerQuestion(question map[string]any, answers answerBank, courseID string, save func(string, string, string, string) (map[string]any, error), source string) (bool, error) {
	title := ""
	if v, ok := question["title"]; ok {
		s, ok := v.(string)
		if !ok {
			if v == nil {
				return false, fmt.Errorf("'NoneType' object is not iterable")
			}
			return false, fmt.Errorf("'%T' object is not iterable", v)
		}
		title = s
	}
	title = course.CleanText(title)
	raw, ok := question["optionList"]
	if !ok {
		raw = []any{}
	}
	if !hasValue(raw) {
		return false, fmt.Errorf("课程题目缺少选项，跳过本门课程")
	}
	optionList, ok := raw.([]any)
	if !ok {
		return false, fmt.Errorf("'%T' object is not iterable", raw)
	}
	var answerIDs []any
	if set, hit := answers[title]; hit {
		for _, item := range optionList {
			opt, ok := item.(map[string]any)
			if !ok {
				if item == nil {
					return false, fmt.Errorf("'NoneType' object is not subscriptable")
				}
				return false, fmt.Errorf("'%T' object is not subscriptable", item)
			}
			content, ok := opt["content"]
			if !ok {
				return false, fmt.Errorf("'content'")
			}
			text, ok := content.(string)
			if !ok {
				if content == nil {
					return false, fmt.Errorf("'NoneType' object is not iterable")
				}
				return false, fmt.Errorf("'%T' object is not iterable", content)
			}
			if _, ok := set[course.CleanText(text)]; ok {
				id, ok := opt["id"]
				if !ok {
					return false, fmt.Errorf("'id'")
				}
				answerIDs = append(answerIDs, id)
			}
		}
	}
	matched := len(answerIDs) > 0
	if len(answerIDs) == 0 {
		opt, ok := optionList[0].(map[string]any)
		if !ok {
			return false, fmt.Errorf("'%T' object is not subscriptable", optionList[0])
		}
		id, ok := opt["id"]
		if !ok {
			return false, fmt.Errorf("'id'")
		}
		answerIDs = []any{id}
	}
	qid, ok := question["id"]
	if !ok {
		return false, fmt.Errorf("'id'")
	}
	res, err := save(courseID, valueString(qid), dumpsIDs(answerIDs), source)
	if err != nil {
		return false, err
	}
	if !jsonx.CodeOK(res, true) {
		return false, fmt.Errorf("课程答案保存失败，跳过本门课程")
	}
	data := res["data"]
	if _, ok := data.([]any); ok {
		return matched, nil
	}
	body, ok := data.(map[string]any)
	if !ok {
		return false, fmt.Errorf("课程答案响应格式异常，跳过本门课程")
	}
	if isRightOK(body["isRight"]) {
		return matched, nil
	}
	label, ok := body["answerLabel"]
	if !ok {
		label = ""
	}
	if !hasValue(label) {
		return false, fmt.Errorf("课后题未通过且缺少反馈答案，跳过本门课程")
	}
	labelText, ok := label.(string)
	if !ok {
		return false, fmt.Errorf("课后题反馈答案格式异常，跳过本门课程")
	}
	letters := map[rune]struct{}{}
	for _, ch := range strings.ReplaceAll(labelText, "-", "") {
		if unicode.IsLetter(ch) {
			letters[ch] = struct{}{}
		}
	}
	if len(letters) == 0 {
		return false, fmt.Errorf("课后题反馈答案格式异常，跳过本门课程")
	}
	answerIDs = nil
	for i, item := range optionList {
		letter := rune('A' + i)
		if _, ok := letters[letter]; !ok {
			continue
		}
		delete(letters, letter)
		opt, ok := item.(map[string]any)
		if !ok {
			return false, fmt.Errorf("'%T' object is not subscriptable", item)
		}
		id, ok := opt["id"]
		if !ok {
			return false, fmt.Errorf("'id'")
		}
		answerIDs = append(answerIDs, id)
	}
	if len(letters) > 0 {
		return false, fmt.Errorf("课后题反馈无法匹配选项，跳过本门课程")
	}
	corrected, err := save(courseID, valueString(qid), dumpsIDs(answerIDs), source)
	if err != nil {
		return false, err
	}
	correctedData, isMap := corrected["data"].(map[string]any)
	if !jsonx.CodeOK(corrected, true) || !isMap || !isRightOK(correctedData["isRight"]) {
		return false, fmt.Errorf("课后题修正后仍未通过，跳过本门课程")
	}
	return false, nil
}

func dumpsIDs(ids []any) string {
	parts := make([]string, len(ids))
	for i, id := range ids {
		b, err := json.Marshal(id)
		if err != nil {
			parts[i] = "null"
			continue
		}
		parts[i] = string(b)
	}
	return "[" + strings.Join(parts, ", ") + "]"
}
