package server

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/hangone/WeBan/internal/assets"
	"github.com/hangone/WeBan/internal/paths"
)

func TestAnswerBankEmbeddedFallbackAndExternalReload(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", "build", "server-bank-tests"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMPDIR", root)
	tmp := t.TempDir()
	oldRoot, oldAnswer, oldBundle, oldAssets := paths.RootAnswerPath, paths.AnswerPath, paths.BundleAnswerPath, assets.Answers
	paths.RootAnswerPath = filepath.Join(tmp, "answer.json")
	paths.AnswerPath = filepath.Join(tmp, "answer", "answer.json")
	paths.BundleAnswerPath = filepath.Join(tmp, "bundle", "answer.json")
	t.Cleanup(func() {
		paths.RootAnswerPath, paths.AnswerPath, paths.BundleAnswerPath, assets.Answers = oldRoot, oldAnswer, oldBundle, oldAssets
	})
	assets.Answers = `{"离线题目":{"optionList":[{"content":"内置答案","isCorrect":1}],"type":1}}`
	var bank answerBank
	bank.setPath(paths.BundleAnswerPath)
	assertPick := func(want int) {
		t.Helper()
		got, err := bank.pick("离 线 题 目？", []string{"内置答案", "外置答案", "根目录答案"})
		if err != nil {
			t.Fatal(err)
		}
		if !got.Hit || len(got.Indexes) != 1 || got.Indexes[0] != want {
			t.Fatalf("pick = %#v, want index %d", got, want)
		}
		if got := bank.errorText(); got != "" {
			t.Fatalf("bank error = %q", got)
		}
	}
	assertPick(0)
	if err := os.MkdirAll(filepath.Dir(paths.AnswerPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(paths.AnswerPath, []byte(`{"离线题目":{"optionList":[{"content":"外置答案","isCorrect":1}],"type":1}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	assertPick(1)
	if err := os.WriteFile(paths.RootAnswerPath, []byte(`{"离线题目":{"optionList":[{"content":"根目录答案","isCorrect":1}],"type":1}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	assertPick(2)
	if err := os.Remove(paths.RootAnswerPath); err != nil {
		t.Fatal(err)
	}
	assertPick(1)
	if err := os.Remove(paths.AnswerPath); err != nil {
		t.Fatal(err)
	}
	assertPick(0)
}

func TestAnswerBankNormalize(t *testing.T) {
	for input, want := range map[string]string{
		"（ ）()【】[]「」『』《》〈〉｛｝{}＜＞<>：:，,。 .；;、!！?？-—－_~～·…\"'“”‘’": "",
		"ＡＢＣ１２３\u3000Σ\t\u00a0É\u2003中🙂＋／＆":                      "abc123σé中🙂+/&",
		"\xffA\xfe": "�a�",
	} {
		if got := normalize(input); got != want {
			t.Errorf("normalize(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestAnswerBankMatchPriorityAndErrors(t *testing.T) {
	index, err := indexAnswers([]byte(`{
		"题": {}, "题？": {"optionList":[
			{"content":"中文题目","isCorrect":"1"},
			{"content":"三个字","isCorrect":true},
			{"content":"中文题目","isCorrect":1},
			{"content":"！","isCorrect":1}
		]},
		"bad":{"optionList":[{"isCorrect":"bad"}]}
	}`))
	if err != nil {
		t.Fatal(err)
	}
	// The first partial match wins even when a later option is exact.
	got, err := index.pick("题", []string{"三个字加一", "三个字", "？", "中文", "中文题目"})
	if err != nil || !slices.Equal(got.Indexes, []int{1, 3}) {
		t.Fatalf("pick = %#v, err = %v", got, err)
	}
	got.Answers[0] = "changed"
	again, err := index.pick("题", []string{"三个字加一"})
	if err != nil || again.Answers[0] != "中文题目" || again.MatchedBy != "none" {
		t.Fatalf("second pick = %#v, err = %v", again, err)
	}
	if _, err := index.pick("bad", nil); err == nil || err.Error() != "invalid literal for int() with base 10: 'bad'" {
		t.Fatalf("bad entry error = %v", err)
	}
}

// handleMatch serializes each ID after picking that item and before the next one.
type reloadOnID func()

func (reload reloadOnID) MarshalJSON() ([]byte, error) {
	reload()
	return []byte(`9007199254740993`), nil
}

func TestAnswerBankMatchSnapshot(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bank.json")
	bank.setPath(path)
	t.Cleanup(func() { bank = answerBank{} })
	write := func(raw string, sec int64) {
		t.Helper()
		if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
			t.Fatal(err)
		}
		stamp := time.Unix(sec, 0)
		if err := os.Chtimes(path, stamp, stamp); err != nil {
			t.Fatal(err)
		}
	}
	write(`{"Q":{"type":1.0,"optionList":[{"content":"<A>&","isCorrect":1}]}}`, 1000)
	reload := reloadOnID(func() {
		write(`{"Q":{"type":2}}`, 2000)
		status, result, err := handleQuery(map[string]any{"title": "Q"})
		if status != 200 || err != nil || result.(pick).Type != json.Number("2") {
			t.Fatalf("query = %d %#v %v", status, result, err)
		}
	})
	status, result, err := handleMatch(map[string]any{"items": []any{
		map[string]any{"title": "Q", "id": reload, "options": []any{"", "A&"}},
		map[string]any{"title": "Ｑ"},
		map[string]any{"title": "missing", "id": "<id>"}, nil,
	}})
	want := `{"ok":true,"total":4,"hits":2,"results":[` +
		`{"hit":true,"type":1.0,"answers":["<A>&"],"indexes":[0],"matchedBy":"text","id":9007199254740993},` +
		`{"hit":true,"type":1.0,"answers":["<A>&"],"indexes":[],"matchedBy":"text","id":null},` +
		`{"hit":false,"id":"<id>"},{"hit":false,"id":null}]}`
	if status != 200 || err != nil || string(result.(rawMsg).raw) != want {
		t.Fatalf("match = %d %s %v", status, result, err)
	}
	write(`{`, 3000)
	got, err := bank.pick("Q", nil)
	if err != nil || got.Type != json.Number("2") || bank.errorText() == "" {
		t.Fatalf("pick after failed reload = %#v, err = %v, bank error = %q", got, err, bank.errorText())
	}
}

func TestAnswerBankConcurrentReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bank.json")
	if err := os.WriteFile(path, []byte(`{"Q":{"optionList":[{"content":"A","isCorrect":1}]}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	b := answerBank{path: path}
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 50 {
				got, err := b.pick("Q", []string{"A"})
				if err != nil || !slices.Equal(got.Indexes, []int{0}) {
					t.Errorf("pick = %#v, err = %v", got, err)
					return
				}
				got.Answers[0] = "changed"
			}
		}()
	}
	for range 10 {
		b.load(true)
	}
	wg.Wait()
}
