package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

func (a *API) GetTenantListWithLetter() (map[string]any, error) {
	q := []kv{{"timestamp", timestamp(10, 3)}}
	return a.postDecode(&call{
		method:         http.MethodPost,
		url:            baseURL + "/pharos/login/getTenantListWithLetter.do",
		query:          q,
		header:         mainHeaders(),
		retryTransport: true,
		logQuery:       true,
	})
}

func (a *API) GetTenantConfig(tenantCode string) (map[string]any, error) {
	if tenantCode == "" {
		tenantCode = a.TenantCode
	}
	data := []kv{{"tenantCode", tenantCode}}
	q := []kv{{"timestamp", timestamp(10, 3)}}
	return a.postDecode(&call{
		method:         http.MethodPost,
		url:            baseURL + "/pharos/login/getTenantConfig.do",
		query:          q,
		body:           []byte(encodeForm(data)),
		header:         mainHeaders(),
		retryTransport: true,
		logQuery:       true,
		logData:        data,
		logDataOn:      true,
	})
}

func (a *API) GetSimpleConfig(tenantCode string) (map[string]any, error) {
	if tenantCode == "" {
		tenantCode = a.TenantCode
	}
	return a.postPharosRead("/pharos/tenantconfig/getSimpleConfig.do", []kv{{"tenantCode", tenantCode}}, 10, 3)
}

func (a *API) GetHelp(tenantCode string) (map[string]any, error) {
	if tenantCode == "" {
		tenantCode = a.TenantCode
	}
	return a.postPharosRead("/pharos/login/getHelp.do", []kv{{"tenantCode", tenantCode}}, 10, 3)
}

func (a *API) RandLetterImage(verifyTime string) ([]byte, error) {
	if verifyTime == "" {
		verifyTime = timestamp(10, 0)
	}
	q := []kv{{"time", verifyTime}}
	_, b, err := a.roundTrip(&call{
		method:   http.MethodGet,
		url:      baseURL + "/pharos/login/randLetterImage.do",
		query:    q,
		logQuery: true,
	})
	return b, err
}

func (a *API) Login(verifyCode string, verifyTime int64) (map[string]any, error) {
	verifyTime = secsOrNow(verifyTime)
	plain := orderedJSON([]kv{
		{"keyNumber", a.Account},
		{"password", a.Password},
		{"tenantCode", a.TenantCode},
		{"time", verifyTime},
		{"verifyCode", verifyCode},
	})
	data := []kv{{"data", encryptLogin([]byte(plain))}}
	q := []kv{{"timestamp", timestamp(10, 3)}}
	result, err := a.postDecode(&call{
		method:    http.MethodPost,
		url:       baseURL + "/pharos/login/login.do",
		query:     q,
		body:      []byte(encodeForm(data)),
		header:    mainHeaders(),
		logQuery:  true,
		logData:   data,
		logDataOn: true,
	})
	if err != nil {
		return nil, err
	}
	if dataMap, ok := result["data"].(map[string]any); ok {
		if tok, ok := dataMap["token"].(string); ok && tok != "" {
			a.User = dataMap
			a.headers.Set("X-Token", tok)
			a.Password = ""
		}
	}
	return result, nil
}

func (a *API) GetUserGuide() (map[string]any, error) {
	return a.postPharosRead("/pharos/userguide/get.do", nil, 10, 3)
}

func (a *API) ListCompletion() (map[string]any, error) {
	return a.postPharosRead("/pharos/index/listCompletion.do", nil, 10, 3)
}

func (a *API) LabIndex() (map[string]any, error) {
	return a.postPharosRead("/pharos/lab/index.do", nil, 10, 1)
}

func (a *API) ListStudyTask() (map[string]any, error) {
	return a.postPharosRead("/pharos/index/listStudyTask.do", nil, 10, 3)
}

func (a *API) ListMyProject(ended int) (map[string]any, error) {
	return a.postPharosRead("/pharos/index/listMyProject.do", []kv{{"ended", nz(ended, 2)}}, 10, 3)
}

func (a *API) ShowProgress(userProjectID string) (map[string]any, error) {
	return a.postPharosRead("/pharos/project/showProgress.do", []kv{{"userProjectId", userProjectID}}, 10, 3)
}

func (a *API) ListValve() (map[string]any, error) {
	return a.postPharosRead("/pharos/index/listValve.do", []kv{
		{"tenantCode", a.TenantCode},
		{"userId", userGet(a.User, "userId", "")},
	}, 10, 3)
}

func (a *API) GetCourseNeighbors(userCourseID string) (map[string]any, error) {
	return a.postPharosRead("/pharos/resource/getNear.do", []kv{{"userCourseId", userCourseID}}, 10, 3)
}

func (a *API) GetCourseRating(courseID string) (map[string]any, error) {
	uid := userField(a.User, "userId")
	data := []kv{
		{"tenantCode", a.TenantCode},
		{"userId", uid},
		{"currentUserId", uid},
		{"targetId", courseID},
		{"service", "/comment/comment/getDetail.api"},
		{"clientId", "operation"},
	}
	data = append(data, kv{"sign", signSHA1("52c203760cf28798a44f6ac4", data)})
	h := mainHeaders()
	h["Token"] = userField(a.User, "token")
	return a.postDecode(&call{
		method:         http.MethodPost,
		url:            "https://safety.mycourse.cn/brainprovider/router",
		body:           []byte(encodeForm(data)),
		header:         h,
		drop:           []string{"X-Token"},
		retryTransport: true,
		logData:        data,
		logDataOn:      true,
	})
}

func (a *API) GetNextTask(userProjectID string) (map[string]any, error) {
	return a.postPharosRead("/pharos/project/getNextTask.do", []kv{{"userProjectId", userProjectID}}, 10, 3)
}

func (a *API) GetProjectSimple(userProjectID string) (map[string]any, error) {
	return a.postPharosRead("/pharos/project/getSimple.do", []kv{{"userProjectId", userProjectID}}, 10, 3)
}

func (a *API) CarouselList() (map[string]any, error) {
	return a.postPharosRead("/pharos/carousel/list.do", nil, 10, 3)
}

func (a *API) GetProjectStat() (map[string]any, error) {
	return a.postPharosRead("/pharos/index/getProjectStat.do", nil, 10, 3)
}

func (a *API) NoticeIndex() (map[string]any, error) {
	return a.postPharosRead("/pharos/notice/index.do", nil, 10, 3)
}

func (a *API) NoticeList() (map[string]any, error) {
	return a.postPharosRead("/pharos/notice/list.do", []kv{{"pageNo", 1}, {"pageSize", 10}}, 10, 3)
}

func (a *API) MyGetInfo() (map[string]any, error) {
	return a.postPharosRead("/pharos/my/getInfo.do", nil, 10, 3)
}

func (a *API) NoticeListMust(batchCode string) (map[string]any, error) {
	return a.postPharosRead("/pharos/notice/listMust.do", []kv{{"batchCode", batchCode}}, 10, 3)
}

func (a *API) ViewMustNotice(noticeID string) (map[string]any, error) {
	return a.postPharos("/pharos/notice/viewMust.do", []kv{{"noticeId", noticeID}}, 10, 3)
}

func (a *API) QuestionnaireListByUserID() (map[string]any, error) {
	return a.postPharosRead("/pharos/questionnaire/listByUserId.do", []kv{
		{"batchCode", userGet(a.User, "batchCode", "")},
	}, 10, 3)
}

func (a *API) GetEbook() (map[string]any, error) {
	return a.postPharosRead("/pharos/login/getEbook.do", nil, 10, 3)
}

func (a *API) EbookRecordList() (map[string]any, error) {
	return a.postPharosRead("/pharos/record/ebook/list.do", nil, 10, 3)
}

func (a *API) ListCategory(userProjectID string, chooseType int) (map[string]any, error) {
	return a.postPharosRead("/pharos/usercourse/listCategory.do", []kv{
		{"userProjectId", userProjectID},
		{"chooseType", nz(chooseType, 3)},
	}, 10, 3)
}

func (a *API) ListCourse(userProjectID, categoryCode string, chooseType int) (map[string]any, error) {
	return a.postPharosRead("/pharos/usercourse/listCourse.do", []kv{
		{"userProjectId", userProjectID},
		{"chooseType", nz(chooseType, 3)},
		{"categoryCode", categoryCode},
	}, 10, 3)
}

func (a *API) ListFlatCourse(userProjectID string, chooseType, pageNo, pageSize int) (map[string]any, error) {
	return a.postPharosRead("/pharos/usercourse/listFlatCourse.do", []kv{
		{"userProjectId", userProjectID},
		{"chooseType", nz(chooseType, 3)},
		{"pageSize", nz(pageSize, 12)},
		{"pageNo", nz(pageNo, 1)},
	}, 10, 3)
}

func (a *API) InitIndex(userProjectID string) (map[string]any, error) {
	return a.postPharos("/pharos/usercourse/initIndex.do", []kv{{"userProjectId", userProjectID}}, 10, 3)
}

func (a *API) Study(courseID, userProjectID string) (map[string]any, error) {
	return a.postPharos("/pharos/usercourse/study.do", []kv{
		{"courseId", courseID},
		{"userProjectId", userProjectID},
	}, 10, 3)
}

func (a *API) GetCourseUrl(courseID, userProjectID string) (map[string]any, error) {
	return a.postPharosRead("/pharos/usercourse/getCourseUrl.do", []kv{
		{"courseId", courseID},
		{"userProjectId", userProjectID},
	}, 10, 3)
}

func (a *API) InvokeCaptcha(userCourseID, userProjectID string) (map[string]any, error) {
	q := []kv{
		{"userCourseId", userCourseID},
		{"userProjectId", userProjectID},
		{"userId", userField(a.User, "userId")},
		{"tenantCode", a.TenantCode},
	}
	status, b, err := a.roundTrip(&call{
		method:   http.MethodGet,
		url:      baseURL + "/pharos/usercourse/getCaptcha.do",
		query:    q,
		logQuery: true,
	})
	if err != nil {
		return nil, err
	}
	res, err := decodeAPI(status, b)
	if err != nil {
		return nil, err
	}
	qid := ""
	if capm, ok := res["captcha"].(map[string]any); ok {
		if v, ok := capm["questionId"]; ok && v != nil {
			qid = formScalar(v)
		}
	}
	q = append(q, kv{"questionId", qid})
	pts := [][2]int{{207, 436}, {67, 424}, {141, 427}}
	coords := make([][2]int, len(pts))
	for i, p := range pts {
		coords[i] = [2]int{p[0] + rand.IntN(11) - 5, p[1] + rand.IntN(11) - 5}
	}
	data := []kv{{"coordinateXYs", coordsJSON(coords)}}
	time.Sleep(3 * time.Second)
	status, b, err = a.roundTrip(&call{
		method:    http.MethodPost,
		url:       baseURL + "/pharos/usercourse/checkCaptcha.do",
		query:     q,
		body:      []byte(encodeForm(data)),
		autoForm:  true,
		logQuery:  true,
		logData:   data,
		logDataOn: true,
	})
	if err != nil {
		return nil, err
	}
	return decodeAPI(status, b)
}

func coordsJSON(pts [][2]int) string {
	var b strings.Builder
	b.WriteByte('[')
	for i, p := range pts {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(`{"x":`)
		b.WriteString(strconv.Itoa(p[0]))
		b.WriteString(`,"y":`)
		b.WriteString(strconv.Itoa(p[1]))
		b.WriteByte('}')
	}
	b.WriteByte(']')
	return b.String()
}

func (a *API) FinishByToken(userCourseID, token, courseType, uniqueNo, referer string) (map[string]any, error) {
	fields := []kv{
		{"userCourseId", userCourseID},
		{"tenantCode", a.TenantCode},
	}
	if uniqueNo != "" {
		fields = append(fields, kv{"uniqueNo", uniqueNo})
	}
	var rawURL string
	switch courseType {
	case "open":
		rawURL = "https://open.mycourse.cn/proteus/usercourse/finish.do"
	case "moon":
		rawURL = "https://moon.mycourse.cn/moonapi/api/study/activity/microCourse/v1/finishedCourse"
	default:
		id := token
		if id == "" {
			id = userCourseID
		}
		rawURL = baseURL + "/pharos/usercourse/v2/" + id + ".do"
	}
	ts, err := strconv.ParseInt(timestamp(13, 0), 10, 64)
	if err != nil {
		return nil, err
	}
	cb := fmt.Sprintf("jQuery3410%d_%d", rand.Int64N(9_000_000_000_000_000)+1_000_000_000_000_000, ts)
	q := append(append([]kv{}, fields...), kv{"callback", cb}, kv{"_", ts + 1})
	if referer == "" {
		referer = mcwkReferer
	}
	status, b, err := a.roundTrip(&call{
		method: http.MethodGet,
		url:    rawURL,
		query:  q,
		header: map[string]string{
			"Accept":  "*/*",
			"Referer": referer,
		},
		drop:     []string{"X-Token", "Origin", "Content-Type"},
		logQuery: true,
	})
	if err != nil {
		return nil, err
	}
	return decodeFinish(status, b)
}

func wkzyFinishURL(rawURL string) string {
	switch {
	case strings.Contains(rawURL, "hndxzy.mycourse.cn"):
		return "http://hndxre.mycourse.cn/wxcourse/addJiaoXueJiHuainfo.action"
	case strings.Contains(rawURL, "wxfreezy.mycourse.cn"):
		return "http://wxf.mycourse.cn/wxfree/addJiaoXueJiHuainfo.action"
	case strings.Contains(rawURL, "aizy.mycourse.cn"):
		return "http://aidsre.mycourse.cn/wxcourse/addJiaoXueJiHuainfo.action"
	case strings.Contains(rawURL, "mzy.mycourse.cn"):
		return "http://mre.mycourse.cn/wxcourse/addJiaoXueJiHuainfo.action"
	case strings.Contains(rawURL, "czy.mycourse.cn"):
		return "http://community.mycourse.cn/wxcourse/addJiaoXueJiHuainfo.action"
	case strings.Contains(rawURL, "testzy.mycourse.cn"):
		return "http://testcp.mycourse.cn/wxcourse/addJiaoXueJiHuainfo.action"
	default:
		return "http://cp.mycourse.cn/wxcourse/addJiaoXueJiHuainfo.action"
	}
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

// WkzyFinishParams 按官方 wx.js 的大小写不敏感规则提取微课完课参数。
func WkzyFinishParams(courseURL string) (userid, jiaoxuejihuaid string, ok bool) {
	userid = queryFold(courseURL, "userid")
	jiaoxuejihuaid = queryFold(courseURL, "jiaoxuejihuaid")
	return userid, jiaoxuejihuaid, userid != "" && jiaoxuejihuaid != ""
}

func (a *API) FinishWkzy(courseURL string) (map[string]any, error) {
	userid, jiaoxuejihuaid, ok := WkzyFinishParams(courseURL)
	if !ok {
		return nil, errors.New("wkzy 课程链接缺少 userid 或 jiaoxuejihuaid")
	}
	referer := courseURL
	if i := strings.Index(referer, "#"); i >= 0 {
		referer = referer[:i]
	}
	ts, err := strconv.ParseInt(timestamp(13, 0), 10, 64)
	if err != nil {
		return nil, err
	}
	cb := fmt.Sprintf("jQuery1640%d_%d", rand.Int64N(9_000_000_000_000_000)+1_000_000_000_000_000, ts)
	q := []kv{
		{"userid", userid},
		{"jiaoxuejihuaid", jiaoxuejihuaid},
		{"callback", cb},
		{"_", ts + 1},
	}
	status, b, err := a.roundTrip(&call{
		method: http.MethodGet,
		url:    wkzyFinishURL(courseURL),
		query:  q,
		header: map[string]string{
			"Accept":  "*/*",
			"Referer": referer,
		},
		drop:     []string{"X-Token", "Origin", "Content-Type"},
		timeout:  10 * time.Second,
		logQuery: true,
	})
	if err != nil {
		return nil, err
	}
	return decodeFinish(status, b)
}

func (a *API) FinishLyra(userActivityID, uniqueNo string) (map[string]any, error) {
	data := []kv{{"userActivityId", userActivityID}}
	if uniqueNo != "" {
		data = append(data, kv{"uniqueNo", uniqueNo})
	}
	return a.postDecode(&call{
		method: http.MethodPost,
		url:    "https://lyra.mycourse.cn/lyraapi/study/course/finish.api",
		body:   []byte(encodeForm(data)),
		header: map[string]string{
			"Origin":  mcwkOrigin,
			"Referer": mcwkReferer,
		},
		drop:      []string{"X-Token"},
		autoForm:  true,
		logData:   data,
		logDataOn: true,
	})
}

func (a *API) ExamListPlan(userProjectID string) (map[string]any, error) {
	return a.postPharosRead("/pharos/exam/listPlan.do", []kv{{"userProjectId", userProjectID}}, 10, 3)
}

func (a *API) ExamBeforePaper(userExamPlanID string) (map[string]any, error) {
	return a.postPharosRead("/pharos/exam/beforePaper.do", []kv{{"userExamPlanId", userExamPlanID}}, 10, 3)
}

func (a *API) ExamPreparePaper(userExamPlanID string) (map[string]any, error) {
	return a.postPharos("/pharos/exam/preparePaper.do", []kv{{"userExamPlanId", userExamPlanID}}, 10, 3)
}

func (a *API) CourseCheck(userCourseID, userProjectID, courseID, randstr, ticket string) (map[string]any, error) {
	data := []kv{
		{"userId", userField(a.User, "userId")},
		{"userCourseId", userCourseID},
		{"userProjectId", userProjectID},
		{"courseId", courseID},
		{"tenantCode", a.TenantCode},
		{"randstr", randstr},
		{"ticket", ticket},
	}
	return a.postDecode(&call{
		method: http.MethodPost,
		url:    baseURL + "/pharos/usercourse/check.do",
		body:   []byte(encodeForm(data)),
		header: map[string]string{
			"Accept":       "*/*",
			"Content-Type": formCTSpace,
			"Origin":       mcwkOrigin,
			"Referer":      mcwkReferer,
		},
		drop:      []string{"X-Token"},
		logData:   data,
		logDataOn: true,
	})
}

func (a *API) ExamCheckVerifyCode(userExamPlanID, verifyCode string, verifyTime int64) (map[string]any, error) {
	return a.postPharos("/pharos/exam/checkVerifyCode.do", []kv{
		{"userExamPlanId", userExamPlanID},
		{"time", secsOrNow(verifyTime)},
		{"verifyCode", verifyCode},
	}, 10, 3)
}

func (a *API) ExamStartPaper(userExamPlanID string) (map[string]any, error) {
	return a.postPharos("/pharos/exam/startPaper.do", []kv{{"userExamPlanId", userExamPlanID}}, 10, 3)
}

func (a *API) ExamRecordQuestion(userExamPlanID, questionID string, useTime int, answerIDs []string, examPlanID string) (map[string]any, error) {
	data := []kv{
		{"userExamPlanId", userExamPlanID},
		{"questionId", questionID},
		{"useTime", useTime},
		{"examPlanId", examPlanID},
	}
	if len(answerIDs) > 0 {
		data = append(data, kv{"answerIds", strings.Join(answerIDs, ",")})
	}
	bodyFields := a.withTenant(data)
	return a.postDecode(&call{
		method:    http.MethodPost,
		url:       baseURL + "/pharos/exam/recordQuestion.do",
		query:     []kv{{"timestamp", timestamp(10, 3)}},
		body:      []byte(encodeForm(bodyFields)),
		header:    mainHeaders(),
		logQuery:  true,
		logData:   bodyFields,
		logDataOn: true,
	})
}

func (a *API) ExamSubmitPaper(userExamPlanID string) (map[string]any, error) {
	return a.postPharos("/pharos/exam/submitPaper.do", []kv{{"userExamPlanId", userExamPlanID}}, 10, 3)
}

func (a *API) ExamFreshPaper(userExamPlanID string) (map[string]any, error) {
	return a.postPharos("/pharos/exam/refreshPaper.do", []kv{{"userExamPlanId", userExamPlanID}}, 10, 3)
}

func (a *API) ExamReviewPaper(userExamID string, isRetake int) (map[string]any, error) {
	return a.postPharosRead("/pharos/exam/reviewPaper.do", []kv{
		{"userExamId", userExamID},
		{"isRetake", nz(isRetake, 2)},
	}, 10, 3)
}

func (a *API) ExamListHistory(examPlanID string, examType int) (map[string]any, error) {
	return a.postPharosRead("/pharos/exam/listHistory.do", []kv{
		{"examPlanId", examPlanID},
		{"examType", examType},
	}, 10, 3)
}

var answerURLs = []string{
	"https://cdn.jsdelivr.net/gh/hangone/WeBan@main/answer/answer.json",
	"https://fastly.jsdelivr.net/gh/hangone/WeBan@main/answer/answer.json",
	"https://gh-proxy.com/https://raw.githubusercontent.com/hangone/WeBan/main/answer/answer.json",
	"https://ghfast.top/https://raw.githubusercontent.com/hangone/WeBan/main/answer/answer.json",
	"https://raw.githubusercontent.com/hangone/WeBan/main/answer/answer.json",
}

func (a *API) DownloadAnswer() (string, error) {
	var last error
	for _, u := range answerURLs {
		for attempt := 0; attempt < 2; attempt++ {
			text, err := a.fetchAnswer(u)
			if err == nil {
				return text, nil
			}
			last = err
			if attempt == 0 {
				time.Sleep(500 * time.Millisecond)
			}
		}
	}
	if last == nil {
		return "", errors.New("题库下载失败：None")
	}
	return "", errors.New("题库下载失败：" + last.Error())
}

func (a *API) fetchAnswer(rawURL string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), defaultTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", err
	}
	req.Header = make(http.Header)
	ua := chromeUA
	if a != nil && a.headers != nil && a.headers.Get("User-Agent") != "" {
		ua = a.headers.Get("User-Agent")
	}
	req.Header.Set("User-Agent", ua)
	resp, err := a.bare.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var v any
	if err := json.Unmarshal(b, &v); err != nil {
		return "", err
	}
	if _, ok := v.(map[string]any); !ok {
		return "", errors.New("题库格式无效：顶层不是 JSON 对象")
	}
	return string(b), nil
}

func (a *API) Apinext(userCourseID, courseID, userProjectID string, step, finish int, nonstr, uniqueNo string) (map[string]any, error) {
	if uniqueNo == "" {
		uniqueNo = newUUID()
	}
	plain := orderedJSON([]kv{
		{"userCourseId", userCourseID},
		{"uniqueNo", uniqueNo},
		{"userId", userField(a.User, "userId")},
		{"courseId", courseID},
		{"userProjectId", userProjectID},
		{"finished", finish},
		{"step", step},
		{"nonstr", nonstr},
		{"tenantCode", a.TenantCode},
	})
	enc := encryptApinext([]byte(plain))
	payload := []kv{{"data", enc}}
	return a.postDecode(&call{
		method: http.MethodPost,
		url:    baseURL + "/jupiterapi/api/statusercourse/v1/next",
		body:   []byte(`{"data": "` + enc + `"}`),
		header: map[string]string{
			"Accept":       "application/json, text/javascript, */*; q=0.01",
			"Content-Type": "application/json",
			"Origin":       mcwkOrigin,
			"Referer":      mcwkReferer,
		},
		drop:      []string{"X-Token"},
		logJSON:   payload,
		logJSONOn: true,
	})
}

func (a *API) ListQuestion(courseID string) (map[string]any, error) {
	return a.mercury([]kv{
		{"service", "mercury.microlecture.listQuestion"},
		{"id", courseID},
	}, true)
}

func (a *API) SaveQuestion(courseID, questionID, answers, source string) (map[string]any, error) {
	if source == "" {
		source = "WEIBAN"
	}
	return a.mercury([]kv{
		{"service", "mercury.microlecture.saveQuestion"},
		{"courseId", courseID},
		{"questionId", questionID},
		{"answers", answers},
		{"userId", userField(a.User, "userId")},
		{"tenantCode", a.TenantCode},
		{"source", source},
	}, false)
}

func (a *API) SaveExamQuestion(courseID, questionID, answers, source string) (map[string]any, error) {
	if source == "" {
		source = "WEIBAN"
	}
	return a.mercury([]kv{
		{"service", "mercury.microlecture.saveExamQuestion"},
		{"courseId", courseID},
		{"questionId", questionID},
		{"answers", answers},
		{"userId", userField(a.User, "userId")},
		{"tenantCode", a.TenantCode},
		{"source", source},
	}, false)
}

func (a *API) mercury(params []kv, retry bool) (map[string]any, error) {
	fields := []kv{
		{"appKey", "00000001"},
		{"format", "json"},
		{"v", "1.0"},
		{"timestamp", timestamp(10, 3)},
		{"clientId", "pharos"},
	}
	for _, p := range params {
		if hasKV(fields, p.k) {
			for i := range fields {
				if fields[i].k == p.k {
					fields[i].v = p.v
				}
			}
			continue
		}
		fields = append(fields, p)
	}
	fields = append(fields, kv{"sign", signSHA1("75uet0kwvnc90xo", fields)})
	return a.postDecode(&call{
		method:         http.MethodPost,
		url:            "https://resource.mycourse.cn/mercuryprovider/router",
		body:           []byte(encodeForm(fields)),
		retryTransport: retry,
		header: map[string]string{
			"Accept":       "*/*",
			"Content-Type": formCTSpace,
			"Origin":       mcwkOrigin,
			"Referer":      mcwkReferer,
		},
		drop:      []string{"X-Token"},
		logData:   fields,
		logDataOn: true,
	})
}
