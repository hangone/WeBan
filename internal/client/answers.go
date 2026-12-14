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
	"sync"
	"time"
	"unicode/utf8"

	"github.com/hangone/WeBan/internal/assets"
	"github.com/hangone/WeBan/internal/course"
	"github.com/hangone/WeBan/internal/jsonx"
	"github.com/hangone/WeBan/internal/paths"
)

func (c *Client) SyncAnswers() error {
	return c.syncAnswers(c.visitExamHistory)
}

func readTextWithRetry(path string) (string, error) {
	data, err := readAnswerFile(path)
	return string(data), err
}

func readAnswerFile(path string) ([]byte, error) {
	delays := [...]time.Duration{200 * time.Millisecond, 500 * time.Millisecond}
	for attempt := 0; ; attempt++ {
		b, err := os.ReadFile(path)
		if err == nil {
			if !utf8.Valid(b) {
				return nil, errors.New("'utf-8' codec can't decode byte")
			}
			return b, nil
		}
		var pe *os.PathError
		if attempt == len(delays) || os.IsNotExist(err) || !errors.As(err, &pe) {
			return nil, err
		}
		time.Sleep(delays[attempt])
	}
}

func pathExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// Study and exam callers only read the published maps. Replace the entire
// snapshot on a change so earlier readers can finish with the previous one.
type answerCache struct {
	mu       sync.Mutex
	fileData []byte
	embedded string
	bank     answerBank
	synced   bool
}

// Compare the contents because an in-place edit can preserve size and mtime.
func sameAnswerFile(path string, data []byte) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	var buf [64 << 10]byte
	for {
		n, err := f.Read(buf[:])
		if n > len(data) || !bytes.Equal(buf[:n], data[:n]) {
			return false
		}
		data = data[n:]
		if err != nil {
			return err == io.EOF && len(data) == 0
		}
	}
}

func (cache *answerCache) savedFile(path string) []byte {
	cache.mu.Lock()
	defer cache.mu.Unlock()
	if cache.synced && sameAnswerFile(path, cache.fileData) {
		return cache.fileData
	}
	return nil
}

func (c *Client) loadAnswers(warn bool) (answerBank, error) {
	cache := &c.answers
	cache.mu.Lock()
	defer cache.mu.Unlock()
	candidates := make([]string, 0, 3)
	for _, p := range []string{paths.RootAnswerPath, paths.AnswerPath, paths.BundleAnswerPath} {
		if pathExists(p) {
			candidates = append(candidates, p)
		}
	}
	if len(candidates) == 0 {
		candidates = append(candidates, paths.BundleAnswerPath)
	}
	var reasons []string
	for _, p := range candidates {
		if cache.fileData != nil && sameAnswerFile(p, cache.fileData) {
			return cache.bank, nil
		}
		data, err := readAnswerFile(p)
		if err != nil {
			reasons = append(reasons, p+": "+err.Error())
			continue
		}
		bank, err := parseAnswers(data)
		if err != nil {
			reasons = append(reasons, p+": "+err.Error())
			continue
		}
		cache.fileData, cache.embedded, cache.bank = data, "", bank
		cache.synced = false
		return bank, nil
	}
	if assets.Answers != "" {
		if cache.embedded == assets.Answers {
			return cache.bank, nil
		}
		bank, err := parseAnswers([]byte(assets.Answers))
		if err == nil {
			cache.fileData, cache.embedded, cache.bank = nil, assets.Answers, bank
			cache.synced = false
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

func parseAnswers(data []byte) (answerBank, error) {
	var raw any
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, err
	}
	obj, ok := raw.(map[string]any)
	if !ok {
		if raw == nil {
			return nil, fmt.Errorf("'NoneType' object has no attribute 'items'")
		}
		return nil, fmt.Errorf("'%T' object has no attribute 'items'", raw)
	}
	bank := make(answerBank, len(obj))
	for title, options := range obj {
		q, err := attrMap(options)
		if err != nil {
			return nil, err
		}
		list, err := optionListOf(q)
		if err != nil {
			return nil, err
		}
		cleanTitle := course.CleanText(title)
		set := bank[cleanTitle]
		if set == nil {
			set = map[string]struct{}{}
			bank[cleanTitle] = set
		}
		for _, item := range list {
			opt, err := optionFields(item)
			if err != nil {
				return nil, err
			}
			correct, ok := opt["isCorrect"]
			if !ok {
				return nil, fmt.Errorf("'isCorrect'")
			}
			if !isCorrect1(correct) {
				continue
			}
			text, err := optionText(opt["content"])
			if err != nil {
				return nil, err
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

func (c *Client) syncAnswers(visitHistory func(merge func(any) error) error) error {
	if err := os.MkdirAll(paths.AnswerDir, 0o755); err != nil {
		c.log.Errorf("题库目录不可用（%s）：%s，跳过题库同步", paths.AnswerDir, err.Error())
		return nil
	}
	var existing string
	for _, p := range []string{paths.RootAnswerPath, paths.AnswerPath, paths.BundleAnswerPath} {
		if pathExists(p) {
			existing = p
			break
		}
	}
	writePath := paths.AnswerPath
	if existing != "" && existing != paths.BundleAnswerPath {
		writePath = existing
	}

	// Decode a previously saved snapshot only when a review adds work.
	var saved []byte
	if existing == writePath {
		saved = c.answers.savedFile(existing)
	}
	var bank normalizedAnswers
	if saved == nil {
		var err error
		bank, err = c.loadSyncBank(existing)
		if err != nil || bank == nil {
			return err
		}
	}
	merge := func(question any) error {
		if bank == nil {
			pairs, err := decodeAnswers(string(saved))
			if err != nil {
				return err
			}
			bank, err = normalizeAnswers(pairs)
			if err != nil {
				return err
			}
		}
		return mergeServerQuestion(c, bank, question)
	}
	if err := visitHistory(merge); err != nil || bank == nil {
		return err
	}
	return c.saveAnswers(writePath, bank)
}

func (c *Client) loadSyncBank(existing string) (normalizedAnswers, error) {
	text := assets.Answers
	var err error
	if existing != "" {
		text, err = readTextWithRetry(existing)
	}
	var pairs []answerPair
	if err == nil && text != "" {
		pairs, err = decodeAnswers(text)
	}
	if err != nil || len(pairs) == 0 {
		c.log.Info("题库不存在或格式错误，正在下载...")
		remote, err := c.api.DownloadAnswer()
		if err != nil {
			c.log.Warningf("题库下载失败：%s，回退本地题库", err.Error())
		} else {
			c.log.Success("题库已从远程下载")
			ps, derr := decodeAnswers(remote)
			if derr != nil {
				c.log.Errorf("下载的题库格式无效：%s", derr.Error())
			} else if len(ps) > 0 {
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
				return nil, nil
			}
		}
	}
	return normalizeAnswers(pairs)
}

func (c *Client) saveAnswers(writePath string, bank normalizedAnswers) error {
	output, err := bank.byTitle()
	if err != nil {
		return err
	}
	body, err := marshalAnswerBank(output)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(writePath), 0o755); err != nil {
		c.log.Errorf("题库保存失败（%s）：%s，本次结果未落盘", writePath, err.Error())
		return nil
	}
	cache := &c.answers
	cache.mu.Lock()
	defer cache.mu.Unlock()
	// Avoid triggering a server reload when the file already matches.
	if !sameAnswerFile(writePath, body) {
		if err := os.WriteFile(writePath, body, 0o644); err != nil {
			c.log.Errorf("题库保存失败（%s）：%s，本次结果未落盘", writePath, err.Error())
			return nil
		}
	}
	if !bytes.Equal(cache.fileData, body) {
		cache.fileData, cache.embedded, cache.bank = body, "", bank.correctAnswers()
	}
	cache.synced = true
	return nil
}

// Reuse the title and option keys cleaned during the merge for the first load.
func (bank normalizedAnswers) correctAnswers() answerBank {
	answers := make(answerBank, len(bank))
	for title, q := range bank {
		set := map[string]struct{}{}
		for text, i := range q.index {
			if isCorrect1(q.Options[i].Correct) {
				set[text] = struct{}{}
			}
		}
		answers[title] = set
	}
	return answers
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
		pairs, derr := decodeAnswers(text)
		if derr != nil {
			c.log.Debugf("本地题库不可用（%s）：%s", p, derr.Error())
			continue
		}
		if len(pairs) > 0 {
			c.writeAnswerBank(text)
			return pairs, true
		}
		c.log.Warningf("本地题库格式无效（%s），继续尝试其他来源", p)
	}
	if assets.Answers != "" {
		pairs, err := decodeAnswers(assets.Answers)
		if err == nil && len(pairs) > 0 {
			c.writeAnswerBank(assets.Answers)
			return pairs, true
		}
	}
	return nil, false
}

func decodeAnswers(text string) ([]answerPair, error) {
	dec := json.NewDecoder(strings.NewReader(text))
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	delim, ok := tok.(json.Delim)
	if !ok || delim != '{' {
		var v any
		return nil, json.Unmarshal([]byte(text), &v)
	}
	var pairs []answerPair
	index := map[string]int{}
	for dec.More() {
		kt, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key, ok := kt.(string)
		if !ok {
			return nil, fmt.Errorf("json key")
		}
		var val any
		if err := dec.Decode(&val); err != nil {
			return nil, err
		}
		// Exact keys keep their first position and last value before cleaning.
		if i, seen := index[key]; seen {
			pairs[i].val = val
			continue
		}
		index[key] = len(pairs)
		pairs = append(pairs, answerPair{key: key, val: val})
	}
	end, err := dec.Token()
	if err != nil {
		return nil, err
	}
	if d, ok := end.(json.Delim); !ok || d != '}' {
		return nil, fmt.Errorf("json object")
	}
	var extra any
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return nil, fmt.Errorf("extra data")
		}
		return nil, err
	}
	return pairs, nil
}

type normOpt struct {
	Content string `json:"content"`
	Correct any    `json:"isCorrect"`
}

type normQ struct {
	Options []normOpt `json:"optionList"`
	Type    any       `json:"type"`

	title   string
	index   map[string]int
	pending []rawOption
}

type normalizedAnswers map[string]*normQ

func normalizeAnswers(pairs []answerPair) (normalizedAnswers, error) {
	bank := make(normalizedAnswers, len(pairs))
	for _, pair := range pairs {
		q, err := attrMap(pair.val)
		if err != nil {
			return nil, err
		}
		list, err := optionListOf(q)
		if err != nil {
			return nil, err
		}
		key := course.CleanText(pair.key)
		entry := bank[key]
		if entry == nil {
			entry = newNormQ(pair.key, q["type"], len(list))
			bank[key] = entry
		} else if runeLen(pair.key) > runeLen(entry.title) {
			entry.title = pair.key
		}
		if err := entry.mergeOptions(list, nil); err != nil {
			return nil, err
		}
	}
	return bank, nil
}

func newNormQ(title string, typ any, size int) *normQ {
	return &normQ{
		title:   title,
		Type:    typ,
		Options: make([]normOpt, 0, size),
		index:   make(map[string]int, size),
	}
}

func (bank normalizedAnswers) byTitle() (map[string]*normQ, error) {
	out := make(map[string]*normQ, len(bank))
	for _, entry := range bank {
		if err := entry.resolvePending(false); err != nil {
			return nil, err
		}
		out[entry.title] = entry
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

func (c *Client) visitExamHistory(visit func(any) error) error {
	ids, err := c.collectProjectIDs()
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := c.visitProjectHistory(id, visit); err != nil {
			return err
		}
	}
	return nil
}

func (c *Client) visitProjectHistory(projectID any, visit func(any) error) error {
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
				if err := visit(qraw); err != nil {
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

func mergeServerQuestion(c *Client, bank normalizedAnswers, raw any) error {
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
	entry := bank[cleanTitle]
	if entry == nil {
		list, err := copiedOptions(answer)
		if err != nil {
			return err
		}
		typ, ok := answer["type"]
		if !ok {
			return fmt.Errorf("'type'")
		}
		entry = newNormQ(serverTitle, typ, len(list))
		entry.pending = list
		bank[cleanTitle] = entry
		c.log.Infof("发现新题：%s", serverTitle)
		for _, opt := range list {
			c.log.Infof("发现题目：%s 新选项：%s", serverTitle, valueString(opt.content))
		}
		return nil
	}
	entry.title = serverTitle
	if err := entry.resolvePending(true); err != nil {
		return err
	}
	incoming, err := optionListOf(answer)
	if err != nil {
		return err
	}
	if err := entry.mergeOptions(incoming, c); err != nil {
		return err
	}
	typ, ok := answer["type"]
	if !ok {
		return fmt.Errorf("'type'")
	}
	entry.Type = typ
	return nil
}

func optionFields(item any) (map[string]any, error) {
	opt, ok := item.(map[string]any)
	if !ok {
		if item == nil {
			return nil, fmt.Errorf("'NoneType' object is not subscriptable")
		}
		return nil, fmt.Errorf("'%T' object is not subscriptable", item)
	}
	if _, ok := opt["content"]; !ok {
		return nil, fmt.Errorf("'content'")
	}
	return opt, nil
}

func optionText(content any) (string, error) {
	text, ok := content.(string)
	if !ok {
		if content == nil {
			return "", fmt.Errorf("'NoneType' object is not iterable")
		}
		return "", fmt.Errorf("'%T' object is not iterable", content)
	}
	return text, nil
}

// A new question checks field presence immediately, but validates text only
// on its next appearance or when the bank is written.
type rawOption struct {
	content any
	correct any
}

func copiedOptions(answer map[string]any) ([]rawOption, error) {
	list, err := optionListOf(answer)
	if err != nil {
		return nil, err
	}
	out := make([]rawOption, 0, len(list))
	for _, item := range list {
		opt, err := optionFields(item)
		if err != nil {
			return nil, err
		}
		correct, ok := opt["isCorrect"]
		if !ok {
			return nil, fmt.Errorf("'isCorrect'")
		}
		out = append(out, rawOption{content: opt["content"], correct: correct})
	}
	return out, nil
}

func (q *normQ) resolvePending(repeated bool) error {
	for _, opt := range q.pending {
		text, err := optionText(opt.content)
		if err != nil {
			return err
		}
		key := course.CleanText(text)
		// Reindexing before another review keeps the last duplicate in
		// the first slot. Final normalization combines duplicates instead.
		if repeated {
			if i, seen := q.index[key]; seen {
				q.Options[i] = normOpt{Content: text, Correct: opt.correct}
				continue
			}
		}
		q.mergeOption(key, text, opt.correct, nil)
	}
	q.pending = nil
	return nil
}

func (q *normQ) mergeOptions(list []any, c *Client) error {
	for _, item := range list {
		opt, err := optionFields(item)
		if err != nil {
			return err
		}
		text, err := optionText(opt["content"])
		if err != nil {
			return err
		}
		correct, ok := opt["isCorrect"]
		if !ok {
			return fmt.Errorf("'isCorrect'")
		}
		q.mergeOption(course.CleanText(text), text, correct, c)
	}
	return nil
}

func (q *normQ) mergeOption(key, text string, correct any, c *Client) {
	i, seen := q.index[key]
	if !seen {
		q.index[key] = len(q.Options)
		q.Options = append(q.Options, normOpt{Content: text, Correct: correct})
		if c != nil {
			c.log.Infof("发现题目：%s 新选项：%s", q.title, text)
		}
		return
	}
	old := &q.Options[i]
	merged := false
	// Local normalization converts a duplicate true to 1. A review only
	// upgrades incorrect options, preserving an existing boolean true.
	if isCorrect1(correct) && (c == nil || !isCorrect1(old.Correct)) {
		old.Correct = 1
		merged = true
	}
	if runeLen(text) > runeLen(old.Content) {
		old.Content = text
		merged = true
	}
	if merged && c != nil {
		c.log.Infof("发现题目：%s 答案合并：%s", q.title, old.Content)
	}
}
