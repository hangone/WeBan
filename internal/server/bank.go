package server

import (
	"bytes"
	"encoding/json"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/hangone/WeBan/internal/assets"
	"github.com/hangone/WeBan/internal/paths"
)

// A reload publishes a new index. Readers keep the old one for their whole batch.
type answerIndex map[string]*answerEntry

type answerEntry struct {
	kind    any
	answers []string
	targets []answerTarget
	err     error
}

type answerTarget struct {
	text         string
	allowPartial bool
}

func indexAnswers(raw []byte) (answerIndex, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		return nil, errf("题库不是 JSON 对象")
	}
	index := make(answerIndex)
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		title, _ := keyTok.(string)
		var entry any
		if err := dec.Decode(&entry); err != nil {
			return nil, err
		}
		key := normalize(title)
		m, ok := entry.(map[string]any)
		if key == "" || !ok {
			continue
		}
		// Report malformed options only when the corresponding title is requested.
		answers, err := correctTexts(m)
		prepared := &answerEntry{kind: m["type"], answers: answers, err: err}
		for _, answer := range answers {
			if target := normalize(answer); target != "" {
				prepared.targets = append(prepared.targets, answerTarget{
					text: target, allowPartial: utf8.RuneCountInString(target) >= 4,
				})
			}
		}
		index[key] = prepared
	}
	if _, err := dec.Token(); err != nil {
		return nil, err
	}
	if dec.More() {
		return nil, errf("Extra data")
	}
	return index, nil
}

func normalize(text string) string {
	return strings.Map(func(r rune) rune {
		if r >= 0xFF01 && r <= 0xFF5E {
			r -= 0xFEE0
		}
		switch r {
		case '(', ')', '【', '】', '[', ']', '「', '」', '『', '』', '《', '》', '〈', '〉',
			'{', '}', '<', '>', ':', ',', '。', '.', ';', '、', '!', '?', '-', '—',
			'_', '~', '·', '…', '"', '\'', '“', '”', '‘', '’':
			return -1
		}
		if unicode.IsSpace(r) {
			return -1
		}
		return unicode.ToLower(r)
	}, text)
}

type answerBank struct {
	mu      sync.Mutex
	path    string
	source  string
	index   answerIndex
	mtime   time.Time
	loaded  bool
	errText string
}

var bank answerBank

func (b *answerBank) setPath(path string) {
	b.mu.Lock()
	b.path = path
	b.mu.Unlock()
}

func (b *answerBank) load(force bool) int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.loadLocked(force)
}

func (b *answerBank) loadLocked(force bool) int {
	source := b.path
	var st os.FileInfo
	var err error
	if source == paths.BundleAnswerPath {
		for _, path := range []string{paths.RootAnswerPath, paths.AnswerPath, paths.BundleAnswerPath} {
			source = path
			st, err = os.Stat(source)
			if err == nil {
				break
			}
		}
	} else {
		st, err = os.Stat(source)
	}
	var mtime time.Time
	var raw []byte
	if err != nil {
		if !os.IsNotExist(err) || assets.Answers == "" {
			b.errText = "题库文件不存在: " + source
			logMessage("WARNING", "%s", b.errText)
			return len(b.index)
		}
		source = ""
		if !force && b.loaded && b.source == source {
			return len(b.index)
		}
		raw = []byte(assets.Answers)
	} else {
		mtime = st.ModTime()
		if !force && b.loaded && source == b.source && mtime.Equal(b.mtime) {
			return len(b.index)
		}
		raw, err = os.ReadFile(source)
		if err != nil {
			b.errText = "题库读取失败: " + err.Error()
			logMessage("WARNING", "%s", b.errText)
			return len(b.index)
		}
	}
	index, err := indexAnswers(raw)
	if err != nil {
		b.errText = "题库读取失败: " + err.Error()
		logMessage("WARNING", "%s", b.errText)
		return len(b.index)
	}
	b.index = index
	b.source = source
	b.mtime = mtime
	b.loaded = true
	b.errText = ""
	logMessage("INFO", "题库已加载：%d 题", len(index))
	return len(index)
}

func (b *answerBank) size() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.index)
}

func (b *answerBank) errorText() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.errText
}

func (b *answerBank) snapshot() answerIndex {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.loadLocked(false)
	if b.index == nil {
		return answerIndex{}
	}
	return b.index
}

type pick struct {
	Hit bool `json:"hit"`
	*answerMatch
	ID json.RawMessage `json:"id,omitempty"`
}

type answerMatch struct {
	Type      any      `json:"type"`
	Answers   []string `json:"answers"`
	Indexes   []int    `json:"indexes"`
	MatchedBy string   `json:"matchedBy"`
}

func (b *answerBank) pick(title string, options []string) (pick, error) {
	return b.snapshot().pick(title, options)
}

func (index answerIndex) pick(title string, options []string) (pick, error) {
	entry := index[normalize(title)]
	if entry == nil {
		return pick{Hit: false}, nil
	}
	if entry.err != nil {
		return pick{}, entry.err
	}
	out := pick{Hit: true, answerMatch: &answerMatch{
		Type:      entry.kind,
		Answers:   slices.Clone(entry.answers),
		Indexes:   []int{},
		MatchedBy: "text",
	}}
	if len(options) == 0 {
		return out, nil
	}
	indexes := make([]int, 0, min(len(entry.targets), len(options)))
	normOpts := make([]string, 0, len(options))
	for _, target := range entry.targets {
		for i, option := range options {
			if i == len(normOpts) {
				normOpts = append(normOpts, normalize(option))
			}
			opt := normOpts[i]
			if opt == "" {
				continue
			}
			if opt == target.text || (target.allowPartial && (strings.Contains(opt, target.text) || strings.Contains(target.text, opt))) {
				if !slices.Contains(indexes, i) {
					indexes = append(indexes, i)
				}
				break
			}
		}
	}
	slices.Sort(indexes)
	out.Indexes = indexes
	if len(indexes) == 0 {
		out.MatchedBy = "none"
	}
	return out, nil
}

func correctTexts(entry map[string]any) ([]string, error) {
	raw, ok := entry["optionList"]
	if !ok || raw == nil {
		return []string{}, nil
	}
	list, ok := raw.([]any)
	if !ok {
		return nil, errf("%s object is not iterable", valueTypeName(raw))
	}
	var out []string
	for _, item := range list {
		m, ok := item.(map[string]any)
		if !ok {
			return nil, errf("%s object has no attribute 'get'", valueTypeName(item))
		}
		v, exists := m["isCorrect"]
		if !exists {
			v = 0
		}
		yes, err := intEqualsOne(v)
		if err != nil {
			return nil, err
		}
		if !yes {
			continue
		}
		c, exists := m["content"]
		if !exists {
			out = append(out, "")
			continue
		}
		out = append(out, valueString(c))
	}
	if out == nil {
		out = []string{}
	}
	return out, nil
}

func optionTexts(body map[string]any) []string {
	v, ok := body["optionList"]
	if !ok || v == nil {
		v, ok = body["options"]
		if !ok {
			v = nil
		}
	}
	if v == nil {
		return nil
	}
	list, ok := v.([]any)
	if !ok {
		return nil
	}
	texts := make([]string, 0, len(list))
	for _, item := range list {
		var s string
		if m, ok := item.(map[string]any); ok {
			c, exists := m["content"]
			if !exists {
				s = ""
			} else {
				s = valueString(c)
			}
		} else {
			s = valueString(item)
		}
		if s != "" {
			texts = append(texts, s)
		}
	}
	return texts
}

func valueString(v any) string {
	switch t := v.(type) {
	case nil:
		return "None"
	case string:
		return t
	case bool:
		if t {
			return "True"
		}
		return "False"
	case json.Number:
		return t.String()
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	default:
		b := appendJSON(nil, t)
		return string(b)
	}
}

func isEmptyValue(v any) bool {
	switch t := v.(type) {
	case nil:
		return true
	case string:
		return t == ""
	case bool:
		return !t
	case json.Number:
		if i, err := t.Int64(); err == nil {
			return i == 0
		}
		f, err := t.Float64()
		return err != nil || f == 0
	case int:
		return t == 0
	case []any:
		return len(t) == 0
	case map[string]any:
		return len(t) == 0
	default:
		return false
	}
}

func intEqualsOne(v any) (bool, error) {
	if isEmptyValue(v) {
		return false, nil
	}
	switch t := v.(type) {
	case bool:
		return t, nil
	case int:
		return t == 1, nil
	case json.Number:
		s := t.String()
		if strings.ContainsAny(s, ".eE") {
			f, err := t.Float64()
			if err != nil {
				return false, err
			}
			return int64(f) == 1, nil
		}
		i, err := t.Int64()
		if err != nil {
			return false, err
		}
		return i == 1, nil
	case string:
		i, err := strconv.Atoi(strings.TrimSpace(t))
		if err != nil {
			return false, errf("invalid literal for int() with base 10: '%s'", t)
		}
		return i == 1, nil
	case float64:
		return int64(t) == 1, nil
	default:
		return false, errf("int() argument must be a real number, not %s", valueTypeName(v))
	}
}

func valueTypeName(v any) string {
	switch v.(type) {
	case string:
		return "'str'"
	case bool:
		return "'bool'"
	case json.Number, float64, int:
		return "'int'"
	case []any:
		return "'list'"
	case map[string]any:
		return "'dict'"
	case nil:
		return "'NoneType'"
	default:
		return "'object'"
	}
}

func firstTruthy(vals ...any) (any, bool) {
	for _, v := range vals {
		if !isEmptyValue(v) {
			return v, true
		}
	}
	return nil, false
}

func orText(v any) string {
	if isEmptyValue(v) {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return valueString(v)
}
