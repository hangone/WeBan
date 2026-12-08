package client

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/hangone/WeBan/internal/assets"
	"github.com/hangone/WeBan/internal/course"
	"github.com/hangone/WeBan/internal/jsonx"
	"github.com/hangone/WeBan/internal/paths"
)

func (c *Client) SyncAnswers() error {
	return c.syncAnswers()
}

func readTextWithRetry(path string) (string, error) {
	delays := []time.Duration{200 * time.Millisecond, 500 * time.Millisecond, time.Second}
	var last error
	for attempt := 0; attempt < 3; attempt++ {
		b, err := os.ReadFile(path)
		if err == nil {
			if !utf8.Valid(b) {
				return "", errors.New("'utf-8' codec can't decode byte")
			}
			return string(b), nil
		}
		if os.IsNotExist(err) {
			return "", err
		}
		var pe *os.PathError
		if !errors.As(err, &pe) {
			return "", err
		}
		last = err
		if attempt == 2 {
			return "", err
		}
		time.Sleep(delays[attempt])
	}
	return "", last
}

func pathExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func (c *Client) loadAnswers(warn bool) (answerBank, error) {
	candidates := make([]string, 0, 3)
	for _, p := range []string{paths.RootAnswerPath, paths.AnswerPath, paths.BundleAnswerPath} {
		if pathExists(p) {
			candidates = append(candidates, p)
		}
	}
	if len(candidates) == 0 {
		candidates = []string{paths.BundleAnswerPath}
	}
	var reasons []string
	for _, p := range candidates {
		text, err := readTextWithRetry(p)
		if err != nil {
			reasons = append(reasons, p+": "+err.Error())
			continue
		}
		bank, err := parseAnswers(text)
		if err != nil {
			reasons = append(reasons, p+": "+err.Error())
			continue
		}
		return bank, nil
	}
	if assets.Answers != "" {
		bank, err := parseAnswers(assets.Answers)
		if err == nil {
			return bank, nil
		}
		reasons = append(reasons, "内置题库: "+err.Error())
	}
	reason := strings.Join(reasons, "；")
	if warn {
		c.log.Warningf("题库加载失败（%s），课后习题将随机作答", reason)
		return answerBank{}, nil
	}
	return nil, &AnswerBankError{Message: "题库不可用（" + reason + "）"}
}

func parseAnswers(text string) (answerBank, error) {
	var raw any
	if err := json.Unmarshal([]byte(text), &raw); err != nil {
		return nil, err
	}
	obj, ok := raw.(map[string]any)
	if !ok {
		if raw == nil {
			return nil, fmt.Errorf("'NoneType' object has no attribute 'items'")
		}
		return nil, fmt.Errorf("'%T' object has no attribute 'items'", raw)
	}
	bank := answerBank{}
	for title, options := range obj {
		q, ok := options.(map[string]any)
		if !ok {
			if options == nil {
				return nil, fmt.Errorf("'NoneType' object has no attribute 'get'")
			}
			return nil, fmt.Errorf("'%T' object has no attribute 'get'", options)
		}
		cleanTitle := course.CleanText(title)
		set := bank[cleanTitle]
		if set == nil {
			set = map[string]struct{}{}
			bank[cleanTitle] = set
		}
		rawList, ok := q["optionList"]
		if !ok {
			continue
		}
		if rawList == nil {
			return nil, fmt.Errorf("'NoneType' object is not iterable")
		}
		list, ok := rawList.([]any)
		if !ok {
			return nil, fmt.Errorf("'%T' object is not iterable", rawList)
		}
		for _, item := range list {
			opt, ok := item.(map[string]any)
			if !ok {
				if item == nil {
					return nil, fmt.Errorf("'NoneType' object is not subscriptable")
				}
				return nil, fmt.Errorf("'%T' object is not subscriptable", item)
			}
			content, ok := opt["content"]
			if !ok {
				return nil, fmt.Errorf("'content'")
			}
			correct, ok := opt["isCorrect"]
			if !ok {
				return nil, fmt.Errorf("'isCorrect'")
			}
			if !isCorrect1(correct) {
				continue
			}
			text, ok := content.(string)
			if !ok {
				if content == nil {
					return nil, fmt.Errorf("'NoneType' object is not iterable")
				}
				return nil, fmt.Errorf("'%T' object is not iterable", content)
			}
			set[course.CleanText(text)] = struct{}{}
		}
	}
	return bank, nil
}

type answerPair struct {
	key string
	val any
}

func (c *Client) syncAnswers() error {
	if err := os.MkdirAll(paths.AnswerDir, 0o755); err != nil {
		c.log.Errorf("题库目录不可用（%s）：%s，跳过题库同步", paths.AnswerDir, err.Error())
		return nil
	}
	var existing string
	hasExisting := false
	for _, p := range []string{paths.RootAnswerPath, paths.AnswerPath, paths.BundleAnswerPath} {
		if pathExists(p) {
			existing = p
			hasExisting = true
			break
		}
	}
	needDownload := !hasExisting && assets.Answers == ""
	var pairs []answerPair
	if hasExisting || assets.Answers != "" {
		text := assets.Answers
		var err error
		if hasExisting {
			text, err = readTextWithRetry(existing)
		}
		if err != nil {
			needDownload = true
		} else {
			val, ps, derr := decodeAnswers(text)
			if derr != nil || !answerObject(val) {
				needDownload = true
			} else {
				pairs = ps
			}
		}
	}
	if needDownload {
		c.log.Info("题库不存在或格式错误，正在下载...")
		remote, err := c.api.DownloadAnswer()
		if err != nil {
			c.log.Warningf("题库下载失败：%s，回退本地题库", err.Error())
		} else {
			c.log.Success("题库已从远程下载")
			val, ps, derr := decodeAnswers(remote)
			if derr != nil {
				c.log.Errorf("下载的题库格式无效：%s", derr.Error())
			} else if answerObject(val) {
				c.writeAnswerBank(remote)
				pairs = ps
			} else {
				c.log.Error("下载的题库格式无效，应为非空 JSON 对象")
			}
		}
		if len(pairs) == 0 {
			var ok bool
			pairs, ok = c.fallbackLocalBank()
			if !ok {
				c.log.Warning("本地无可用题库，本次跳过题库同步")
				return nil
			}
		}
	}
	if len(pairs) == 0 {
		c.log.Error("题库加载失败")
		return nil
	}
	bank, err := normalizeAnswers(pairs)
	if err != nil {
		return err
	}
	keyByClean := map[string]string{}
	for title := range bank {
		keyByClean[course.CleanText(title)] = title
	}
	ids, err := c.collectProjectIDs()
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := c.mergeExamHistory(bank, keyByClean, id); err != nil {
			return err
		}
	}
	mergedPairs := make([]answerPair, 0, len(bank))
	for title, entry := range bank {
		mergedPairs = append(mergedPairs, answerPair{key: title, val: entry})
	}
	bank, err = normalizeAnswers(mergedPairs)
	if err != nil {
		return err
	}
	writePath := paths.AnswerPath
	if hasExisting && existing != paths.BundleAnswerPath {
		writePath = existing
	}
	body, err := marshalAnswerBank(bank)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(writePath), 0o755); err != nil {
		c.log.Errorf("题库保存失败（%s）：%s，本次结果未落盘", writePath, err.Error())
		return nil
	}
	if err := os.WriteFile(writePath, body, 0o644); err != nil {
		c.log.Errorf("题库保存失败（%s）：%s，本次结果未落盘", writePath, err.Error())
	}
	return nil
}

func (c *Client) writeAnswerBank(text string) {
	if err := os.MkdirAll(paths.AnswerDir, 0o755); err != nil {
		c.log.Errorf("题库写入失败（%s）：%s", paths.AnswerPath, err.Error())
		return
	}
	if err := os.WriteFile(paths.AnswerPath, []byte(text), 0o644); err != nil {
		c.log.Errorf("题库写入失败（%s）：%s", paths.AnswerPath, err.Error())
	}
}

func (c *Client) fallbackLocalBank() ([]answerPair, bool) {
	for _, p := range []string{paths.RootAnswerPath, paths.AnswerPath, paths.BundleAnswerPath} {
		text, err := readTextWithRetry(p)
		if err != nil {
			c.log.Debugf("本地题库不可用（%s）：%s", p, err.Error())
			continue
		}
		val, pairs, derr := decodeAnswers(text)
		if derr != nil {
			c.log.Debugf("本地题库不可用（%s）：%s", p, derr.Error())
			continue
		}
		if answerObject(val) {
			c.writeAnswerBank(text)
			return pairs, true
		}
		c.log.Warningf("本地题库格式无效（%s），继续尝试其他来源", p)
	}
	if assets.Answers != "" {
		val, pairs, err := decodeAnswers(assets.Answers)
		if err == nil && answerObject(val) {
			c.writeAnswerBank(assets.Answers)
			return pairs, true
		}
	}
	return nil, false
}

func answerObject(v any) bool {
	m, ok := v.(map[string]any)
	return ok && len(m) > 0
}

func decodeAnswers(text string) (any, []answerPair, error) {
	dec := json.NewDecoder(strings.NewReader(text))
	tok, err := dec.Token()
	if err != nil {
		return nil, nil, err
	}
	delim, ok := tok.(json.Delim)
	if !ok || delim != '{' {
		var v any
		if err := json.Unmarshal([]byte(text), &v); err != nil {
			return nil, nil, err
		}
		return v, nil, nil
	}
	obj := map[string]any{}
	var pairs []answerPair
	index := map[string]int{}
	for dec.More() {
		kt, err := dec.Token()
		if err != nil {
			return nil, nil, err
		}
		key, ok := kt.(string)
		if !ok {
			return nil, nil, fmt.Errorf("json key")
		}
		var val any
		if err := dec.Decode(&val); err != nil {
			return nil, nil, err
		}
		obj[key] = val
		if i, seen := index[key]; seen {
			pairs[i].val = val
			continue
		}
		index[key] = len(pairs)
		pairs = append(pairs, answerPair{key: key, val: val})
	}
	end, err := dec.Token()
	if err != nil {
		return nil, nil, err
	}
	if d, ok := end.(json.Delim); !ok || d != '}' {
		return nil, nil, fmt.Errorf("json object")
	}
	var extra any
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return nil, nil, fmt.Errorf("extra data")
		}
		return nil, nil, err
	}
	return obj, pairs, nil
}

type normOpt struct {
	content string
	correct any
}

type normQ struct {
	title string
	typ   any
	opts  []normOpt
	index map[string]int
}

func normalizeAnswers(pairs []answerPair) (map[string]any, error) {
	var order []*normQ
	byClean := map[string]*normQ{}
	for _, pair := range pairs {
		q, ok := pair.val.(map[string]any)
		if !ok {
			if pair.val == nil {
				return nil, fmt.Errorf("'NoneType' object has no attribute 'get'")
			}
			return nil, fmt.Errorf("'%T' object has no attribute 'get'", pair.val)
		}
		cleanTitle := course.CleanText(pair.key)
		entry := byClean[cleanTitle]
		if entry == nil {
			var typ any
			if v, ok := q["type"]; ok {
				typ = v
			}
			entry = &normQ{title: pair.key, typ: typ, index: map[string]int{}}
			byClean[cleanTitle] = entry
			order = append(order, entry)
		} else if runeLen(pair.key) > runeLen(entry.title) {
			entry.title = pair.key
		}
		list, err := optionListOf(q)
		if err != nil {
			return nil, err
		}
		for _, item := range list {
			opt, ok := item.(map[string]any)
			if !ok {
				if item == nil {
					return nil, fmt.Errorf("'NoneType' object is not subscriptable")
				}
				return nil, fmt.Errorf("'%T' object is not subscriptable", item)
			}
			content, ok := opt["content"]
			if !ok {
				return nil, fmt.Errorf("'content'")
			}
			text, ok := content.(string)
			if !ok {
				if content == nil {
					return nil, fmt.Errorf("'NoneType' object is not iterable")
				}
				return nil, fmt.Errorf("'%T' object is not iterable", content)
			}
			correct, ok := opt["isCorrect"]
			if !ok {
				return nil, fmt.Errorf("'isCorrect'")
			}
			key := course.CleanText(text)
			if i, seen := entry.index[key]; seen {
				old := &entry.opts[i]
				if runeLen(text) > runeLen(old.content) {
					old.content = text
				}
				if isCorrect1(correct) {
					old.correct = 1
				}
				continue
			}
			entry.index[key] = len(entry.opts)
			entry.opts = append(entry.opts, normOpt{content: text, correct: correct})
		}
	}
	out := map[string]any{}
	for _, entry := range order {
		opts := make([]any, 0, len(entry.opts))
		for _, opt := range entry.opts {
			opts = append(opts, map[string]any{
				"content":   opt.content,
				"isCorrect": opt.correct,
			})
		}
		out[entry.title] = map[string]any{
			"type":       entry.typ,
			"optionList": opts,
		}
	}
	return out, nil
}

func optionListOf(q map[string]any) ([]any, error) {
	raw, ok := q["optionList"]
	if !ok {
		return []any{}, nil
	}
	if raw == nil {
		return nil, fmt.Errorf("'NoneType' object is not iterable")
	}
	list, ok := raw.([]any)
	if !ok {
		return nil, fmt.Errorf("'%T' object is not iterable", raw)
	}
	return list, nil
}

func runeLen(s string) int { return utf8.RuneCountInString(s) }

func marshalAnswerBank(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func (c *Client) collectProjectIDs() ([]any, error) {
	var ids []any
	for _, ended := range []int{2, 1} {
		res, err := c.api.ListMyProject(ended)
		if err != nil {
			return nil, err
		}
		part, err := userProjectIDs(res)
		if err != nil {
			return nil, err
		}
		ids = append(ids, part...)
	}
	comp, err := c.api.ListCompletion()
	if err != nil {
		return nil, err
	}
	if !jsonx.CodeOK(comp, true) {
		c.log.Errorf("获取模块完成情况失败：%s", dump(comp))
	}
	showLab, err := labShown(comp)
	if err != nil {
		return nil, err
	}
	if !showLab {
		return ids, nil
	}
	c.log.Info("加载实验室课程")
	lab, err := c.api.LabIndex()
	if err != nil {
		return nil, err
	}
	if !jsonx.CodeOK(lab, true) {
		c.log.Errorf("获取实验室课程失败：%s", dump(lab))
	}
	id, err := labCurrentID(lab)
	if err != nil {
		return nil, err
	}
	ids = append(ids, id)
	return ids, nil
}

func userProjectIDs(res map[string]any) ([]any, error) {
	raw, ok := res["data"]
	if !ok {
		return []any{}, nil
	}
	if raw == nil {
		return nil, fmt.Errorf("'NoneType' object is not iterable")
	}
	list, ok := raw.([]any)
	if !ok {
		return nil, fmt.Errorf("'%T' object is not iterable", raw)
	}
	out := make([]any, 0, len(list))
	for _, item := range list {
		m, ok := item.(map[string]any)
		if !ok {
			if item == nil {
				return nil, fmt.Errorf("'NoneType' object is not subscriptable")
			}
			return nil, fmt.Errorf("'%T' object is not subscriptable", item)
		}
		id, ok := m["userProjectId"]
		if !ok {
			return nil, fmt.Errorf("'userProjectId'")
		}
		out = append(out, id)
	}
	return out, nil
}

func labShown(comp map[string]any) (bool, error) {
	raw, ok := comp["data"]
	if !ok {
		return false, nil
	}
	if raw == nil {
		return false, fmt.Errorf("'NoneType' object is not iterable")
	}
	list, ok := raw.([]any)
	if !ok {
		return false, fmt.Errorf("'%T' object is not iterable", raw)
	}
	for _, item := range list {
		d, ok := item.(map[string]any)
		if !ok {
			if item == nil {
				return false, fmt.Errorf("'NoneType' object is not subscriptable")
			}
			return false, fmt.Errorf("'%T' object is not subscriptable", item)
		}
		show, ok := d["showable"]
		if !ok {
			return false, fmt.Errorf("'showable'")
		}
		if !equalsOne(show) {
			continue
		}
		mod, ok := d["module"]
		if !ok {
			return false, fmt.Errorf("'module'")
		}
		if s, ok := mod.(string); ok && s == "labProject" {
			return true, nil
		}
	}
	return false, nil
}

func labCurrentID(lab map[string]any) (any, error) {
	data, ok := lab["data"]
	if !ok {
		data = map[string]any{}
	}
	dm, err := attrMap(data)
	if err != nil {
		return nil, err
	}
	current, ok := dm["current"]
	if !ok {
		current = map[string]any{}
	}
	cm, err := attrMap(current)
	if err != nil {
		return nil, err
	}
	id, ok := cm["userProjectId"]
	if !ok {
		return nil, nil
	}
	return id, nil
}

func attrMap(v any) (map[string]any, error) {
	if v == nil {
		return nil, fmt.Errorf("'NoneType' object has no attribute 'get'")
	}
	m, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("'%T' object has no attribute 'get'", v)
	}
	return m, nil
}

func (c *Client) mergeExamHistory(bank map[string]any, keyByClean map[string]string, projectID any) error {
	plansRes, err := c.api.ExamListPlan(valueString(projectID))
	if err != nil {
		return err
	}
	plans, err := dataList(plansRes)
	if err != nil {
		return err
	}
	for _, raw := range plans {
		plan, ok := raw.(map[string]any)
		if !ok {
			if raw == nil {
				return fmt.Errorf("'NoneType' object is not subscriptable")
			}
			return fmt.Errorf("'%T' object is not subscriptable", raw)
		}
		planID, ok := plan["examPlanId"]
		if !ok {
			return fmt.Errorf("'examPlanId'")
		}
		examType, ok := plan["examType"]
		if !ok {
			return fmt.Errorf("'examType'")
		}
		histRes, err := c.api.ExamListHistory(valueString(planID), jsonx.Int(examType))
		if err != nil {
			return err
		}
		histories, err := dataList(histRes)
		if err != nil {
			return err
		}
		for _, hraw := range histories {
			history, ok := hraw.(map[string]any)
			if !ok {
				if hraw == nil {
					return fmt.Errorf("'NoneType' object is not subscriptable")
				}
				return fmt.Errorf("'%T' object is not subscriptable", hraw)
			}
			hid, ok := history["id"]
			if !ok {
				return fmt.Errorf("'id'")
			}
			retake, ok := history["isRetake"]
			if !ok {
				return fmt.Errorf("'isRetake'")
			}
			review, err := c.api.ExamReviewPaper(valueString(hid), jsonx.Int(retake))
			if err != nil {
				return err
			}
			data, ok := review["data"]
			if !ok || data == nil {
				return fmt.Errorf("'NoneType' object has no attribute 'get'")
			}
			dm, ok := data.(map[string]any)
			if !ok {
				return fmt.Errorf("'%T' object has no attribute 'get'", data)
			}
			questions, err := questionsOf(dm)
			if err != nil {
				return err
			}
			for _, qraw := range questions {
				if err := mergeServerQuestion(c, bank, keyByClean, qraw); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func dataList(res map[string]any) ([]any, error) {
	raw, ok := res["data"]
	if !ok {
		return []any{}, nil
	}
	if raw == nil {
		return nil, fmt.Errorf("'NoneType' object is not iterable")
	}
	list, ok := raw.([]any)
	if !ok {
		return nil, fmt.Errorf("'%T' object is not iterable", raw)
	}
	return list, nil
}

func questionsOf(data map[string]any) ([]any, error) {
	raw, ok := data["questions"]
	if !ok {
		return []any{}, nil
	}
	if raw == nil {
		return nil, fmt.Errorf("'NoneType' object is not iterable")
	}
	list, ok := raw.([]any)
	if !ok {
		return nil, fmt.Errorf("'%T' object is not iterable", raw)
	}
	return list, nil
}

func mergeServerQuestion(c *Client, bank map[string]any, keyByClean map[string]string, raw any) error {
	answer, ok := raw.(map[string]any)
	if !ok {
		if raw == nil {
			return fmt.Errorf("'NoneType' object is not subscriptable")
		}
		return fmt.Errorf("'%T' object is not subscriptable", raw)
	}
	titleRaw, ok := answer["title"]
	if !ok {
		return fmt.Errorf("'title'")
	}
	serverTitle, ok := titleRaw.(string)
	if !ok {
		if titleRaw == nil {
			return fmt.Errorf("'NoneType' object is not iterable")
		}
		return fmt.Errorf("'%T' object is not iterable", titleRaw)
	}
	cleanTitle := course.CleanText(serverTitle)
	oldKey, found := keyByClean[cleanTitle]
	if !found {
		list, err := copiedOptions(answer)
		if err != nil {
			return err
		}
		typ, ok := answer["type"]
		if !ok {
			return fmt.Errorf("'type'")
		}
		bank[serverTitle] = map[string]any{
			"type":       typ,
			"optionList": list,
		}
		keyByClean[cleanTitle] = serverTitle
		c.log.Infof("发现新题：%s", serverTitle)
		for _, item := range list {
			opt := item.(map[string]any)
			c.log.Infof("发现题目：%s 新选项：%s", serverTitle, valueString(opt["content"]))
		}
		return nil
	}
	entry, ok := bank[oldKey].(map[string]any)
	if !ok {
		return fmt.Errorf("'dict' object has no attribute 'get'")
	}
	if oldKey != serverTitle {
		delete(bank, oldKey)
		bank[serverTitle] = entry
		keyByClean[cleanTitle] = serverTitle
	}
	opts, index, err := indexedOptions(entry)
	if err != nil {
		return err
	}
	incoming, err := optionListOf(answer)
	if err != nil {
		return err
	}
	for _, item := range incoming {
		opt, ok := item.(map[string]any)
		if !ok {
			if item == nil {
				return fmt.Errorf("'NoneType' object is not subscriptable")
			}
			return fmt.Errorf("'%T' object is not subscriptable", item)
		}
		content, ok := opt["content"]
		if !ok {
			return fmt.Errorf("'content'")
		}
		text, ok := content.(string)
		if !ok {
			if content == nil {
				return fmt.Errorf("'NoneType' object is not iterable")
			}
			return fmt.Errorf("'%T' object is not iterable", content)
		}
		correct, ok := opt["isCorrect"]
		if !ok {
			return fmt.Errorf("'isCorrect'")
		}
		key := course.CleanText(text)
		i, seen := index[key]
		if !seen {
			index[key] = len(opts)
			opts = append(opts, map[string]any{"content": text, "isCorrect": correct})
			c.log.Infof("发现题目：%s 新选项：%s", serverTitle, text)
			continue
		}
		old := opts[i]
		merged := false
		if isCorrect1(correct) && !isCorrect1(old["isCorrect"]) {
			old["isCorrect"] = 1
			merged = true
		}
		oldText, _ := old["content"].(string)
		if runeLen(text) > runeLen(oldText) {
			old["content"] = text
			oldText = text
			merged = true
		}
		if merged {
			c.log.Infof("发现题目：%s 答案合并：%s", serverTitle, oldText)
		}
	}
	list := make([]any, len(opts))
	for i, opt := range opts {
		list[i] = opt
	}
	entry["optionList"] = list
	typ, ok := answer["type"]
	if !ok {
		return fmt.Errorf("'type'")
	}
	entry["type"] = typ
	return nil
}

func copiedOptions(answer map[string]any) ([]any, error) {
	list, err := optionListOf(answer)
	if err != nil {
		return nil, err
	}
	out := make([]any, 0, len(list))
	for _, item := range list {
		opt, ok := item.(map[string]any)
		if !ok {
			if item == nil {
				return nil, fmt.Errorf("'NoneType' object is not subscriptable")
			}
			return nil, fmt.Errorf("'%T' object is not subscriptable", item)
		}
		content, ok := opt["content"]
		if !ok {
			return nil, fmt.Errorf("'content'")
		}
		correct, ok := opt["isCorrect"]
		if !ok {
			return nil, fmt.Errorf("'isCorrect'")
		}
		out = append(out, map[string]any{"content": content, "isCorrect": correct})
	}
	return out, nil
}

func indexedOptions(entry map[string]any) ([]map[string]any, map[string]int, error) {
	list, err := optionListOf(entry)
	if err != nil {
		return nil, nil, err
	}
	opts := make([]map[string]any, 0, len(list))
	index := map[string]int{}
	for _, item := range list {
		opt, ok := item.(map[string]any)
		if !ok {
			if item == nil {
				return nil, nil, fmt.Errorf("'NoneType' object is not subscriptable")
			}
			return nil, nil, fmt.Errorf("'%T' object is not subscriptable", item)
		}
		content, ok := opt["content"]
		if !ok {
			return nil, nil, fmt.Errorf("'content'")
		}
		text, ok := content.(string)
		if !ok {
			if content == nil {
				return nil, nil, fmt.Errorf("'NoneType' object is not iterable")
			}
			return nil, nil, fmt.Errorf("'%T' object is not iterable", content)
		}
		key := course.CleanText(text)
		if i, seen := index[key]; seen {
			opts[i] = opt
			continue
		}
		index[key] = len(opts)
		opts = append(opts, opt)
	}
	return opts, index, nil
}
