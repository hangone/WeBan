package server

import (
	"bytes"
	"encoding/json"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/hangone/WeBan/internal/assets"
	"github.com/hangone/WeBan/internal/paths"
)

var punct = string([]rune{
	'（', '）', '(', ')', '【', '】', '[', ']', '「', '」', '『', '』',
	'《', '》', '〈', '〉', '｛', '｝', '{', '}', '＜', '＞', '<', '>',
	'：', ':', '，', ',', '。', '.', '；', ';', '、', '!', '！', '?', '？',
	'-', '—', '－', '_', '~', '～', '·', '…', '"', '\'', '“', '”', '‘', '’',
})

func indexAnswers(raw []byte) (map[string]map[string]any, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		return nil, errf("题库不是 JSON 对象")
	}
	index := map[string]map[string]any{}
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
		index[key] = m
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
	if text == "" {
		return ""
	}
	var b strings.Builder
	b.Grow(len(text))
	for _, r := range text {
		switch {
		case r >= 0xFF01 && r <= 0xFF5E:
			r -= 0xFEE0
		case r == 0x3000:
			r = ' '
		}
		b.WriteRune(unicode.ToLower(r))
	}
	s := b.String()
	b.Reset()
	for _, r := range s {
		if unicode.IsSpace(r) || strings.ContainsRune(punct, r) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

type answerBank struct {
	mu      sync.Mutex
	path    string
	source  string
	index   map[string]map[string]any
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
	if source == paths.BundleAnswerPath {
		for _, path := range []string{paths.RootAnswerPath, paths.AnswerPath, paths.BundleAnswerPath} {
			if _, err := os.Stat(path); err == nil {
				source = path
				break
			}
		}
	}
	st, err := os.Stat(source)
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

func (b *answerBank) lookup(title string) map[string]any {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.loadLocked(false)
	if b.index == nil {
		return nil
	}
	return b.index[normalize(title)]
}

type pick struct {
	Hit       bool
	Type      any
	Answers   []string
	Indexes   []int
	MatchedBy string
	hasMatch  bool
	ID        json.RawMessage
	withID    bool
}

func (p pick) MarshalJSON() ([]byte, error) {
	var buf []byte
	buf = append(buf, `{"hit":`...)
	if p.Hit {
		buf = append(buf, "true"...)
	} else {
		buf = append(buf, "false"...)
	}
	if p.hasMatch || p.Hit {
		buf = append(buf, `,"type":`...)
		buf = appendJSON(buf, p.Type)
		buf = append(buf, `,"answers":`...)
		if p.Answers == nil {
			p.Answers = []string{}
		}
		buf = appendJSON(buf, p.Answers)
		buf = append(buf, `,"indexes":`...)
		if p.Indexes == nil {
			p.Indexes = []int{}
		}
		buf = appendJSON(buf, p.Indexes)
		buf = append(buf, `,"matchedBy":`...)
		buf = appendJSON(buf, p.MatchedBy)
	}
	if p.withID {
		buf = append(buf, `,"id":`...)
		if len(p.ID) == 0 {
			buf = append(buf, "null"...)
		} else {
			buf = append(buf, p.ID...)
		}
	}
	buf = append(buf, '}')
	return buf, nil
}

func (b *answerBank) pick(title string, options []string) (pick, error) {
	entry := b.lookup(title)
	if entry == nil {
		return pick{Hit: false}, nil
	}
	answers, err := correctTexts(entry)
	if err != nil {
		return pick{}, err
	}
	out := pick{
		Hit:       true,
		Type:      entry["type"],
		Answers:   answers,
		Indexes:   []int{},
		MatchedBy: "text",
		hasMatch:  true,
	}
	if len(options) == 0 {
		return out, nil
	}
	normOpts := make([]string, len(options))
	for i, o := range options {
		normOpts[i] = normalize(o)
	}
	var indexes []int
	for _, want := range answers {
		target := normalize(want)
		if target == "" {
			continue
		}
		for i, opt := range normOpts {
			if opt == "" {
				continue
			}
			if opt == target || (utf8.RuneCountInString(target) >= 4 && (strings.Contains(opt, target) || strings.Contains(target, opt))) {
				if !containsInt(indexes, i) {
					indexes = append(indexes, i)
				}
				break
			}
		}
	}
	sort.Ints(indexes)
	if indexes == nil {
		indexes = []int{}
	}
	out.Indexes = indexes
	if len(indexes) == 0 {
		out.MatchedBy = "none"
	}
	return out, nil
}

func containsInt(list []int, n int) bool {
	for _, v := range list {
		if v == n {
			return true
		}
	}
	return false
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
	var texts []string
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
