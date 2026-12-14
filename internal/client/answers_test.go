package client

import (
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/hangone/WeBan/internal/assets"
	"github.com/hangone/WeBan/internal/course"
	"github.com/hangone/WeBan/internal/logx"
	"github.com/hangone/WeBan/internal/paths"
)

func setupAnswerPaths(t testing.TB) {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", "build", "client-bank-tests"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMPDIR", root)
	tmp := t.TempDir()
	oldDir := paths.AnswerDir
	oldRoot, oldAnswer, oldBundle, oldAssets := paths.RootAnswerPath, paths.AnswerPath, paths.BundleAnswerPath, assets.Answers
	paths.RootAnswerPath = filepath.Join(tmp, "answer.json")
	paths.AnswerDir = filepath.Join(tmp, "answer")
	paths.AnswerPath = filepath.Join(paths.AnswerDir, "answer.json")
	paths.BundleAnswerPath = filepath.Join(tmp, "bundle", "answer.json")
	t.Cleanup(func() {
		paths.AnswerDir = oldDir
		paths.RootAnswerPath, paths.AnswerPath, paths.BundleAnswerPath, assets.Answers = oldRoot, oldAnswer, oldBundle, oldAssets
	})
}

func TestLoadAnswersUsesEmbeddedBankAndExternalOverrides(t *testing.T) {
	setupAnswerPaths(t)
	assets.Answers = `{"离线题目":{"optionList":[{"content":"内置答案","isCorrect":1}],"type":1}}`
	client := &Client{log: logx.System()}
	assertAnswer := func(want string) {
		t.Helper()
		bank, err := client.loadAnswers(false)
		if err != nil {
			t.Fatal(err)
		}
		answers := bank[course.CleanText("离线题目")]
		if _, ok := answers[course.CleanText(want)]; !ok || len(answers) != 1 {
			t.Fatalf("answers = %#v, want %q", answers, want)
		}
	}
	assertAnswer("内置答案")
	if err := os.MkdirAll(filepath.Dir(paths.AnswerPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(paths.AnswerPath, []byte(`{"离线题目":{"optionList":[{"content":"外置答案","isCorrect":1}],"type":1}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	assertAnswer("外置答案")
	if err := os.WriteFile(paths.RootAnswerPath, []byte(`{"离线题目":{"optionList":[{"content":"根目录答案","isCorrect":1}],"type":1}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	assertAnswer("根目录答案")
	if err := os.Remove(paths.RootAnswerPath); err != nil {
		t.Fatal(err)
	}
	assertAnswer("外置答案")
	if err := os.WriteFile(paths.AnswerPath, []byte(`{`), 0o600); err != nil {
		t.Fatal(err)
	}
	assertAnswer("内置答案")
	assets.Answers = `{"离线题目":{"optionList":[{"content":"新答案","isCorrect":true}]}}`
	assertAnswer("新答案")
}

func TestLoadAnswersDetectsInPlaceEdit(t *testing.T) {
	setupAnswerPaths(t)
	assets.Answers = ""
	client := &Client{log: logx.System()}
	load := func(data string) answerBank {
		t.Helper()
		if err := os.WriteFile(paths.RootAnswerPath, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		stamp := time.Unix(1000, 0)
		if err := os.Chtimes(paths.RootAnswerPath, stamp, stamp); err != nil {
			t.Fatal(err)
		}
		bank, err := client.loadAnswers(false)
		if err != nil {
			t.Fatal(err)
		}
		return bank
	}
	old := load(`{"A":{}}`)
	current := load(`{"B":{}}`)
	if old["A"] == nil || current["B"] == nil || current["A"] != nil {
		t.Fatalf("old %v, current %v", old, current)
	}
	if err := os.Remove(paths.RootAnswerPath); err != nil {
		t.Fatal(err)
	}
	if bank, err := client.loadAnswers(false); err == nil || bank != nil {
		t.Fatalf("deleted file returned %v, %v", bank, err)
	}
	if bank, err := client.loadAnswers(true); err != nil || len(bank) != 0 {
		t.Fatalf("warning mode returned %v, %v", bank, err)
	}
}

func TestSaveAnswersMatchesFreshLoad(t *testing.T) {
	setupAnswerPaths(t)
	client := &Client{log: logx.System()}
	assets.Answers = `{
		"Empty":{},
		"Q!":{"optionList":[{"content":"A","isCorrect":0}]},
		"Q":{"optionList":[{"content":"A!!","isCorrect":true},{"content":"B","isCorrect":"1"}]}
	}`
	emptyHistory := func(func(any) error) error { return nil }
	if err := client.syncAnswers(emptyHistory); err != nil {
		t.Fatal(err)
	}
	newQuestion := map[string]any{"title": "New?", "type": 1, "optionList": []any{
		map[string]any{"content": "C!", "isCorrect": 1},
	}}
	if err := client.syncAnswers(func(merge func(any) error) error {
		if err := merge(newQuestion); err != nil {
			return err
		}
		return merge(map[string]any{"title": "Q?", "type": 1, "optionList": []any{
			map[string]any{"content": "B!", "isCorrect": true},
		}})
	}); err != nil {
		t.Fatal(err)
	}
	if err := client.syncAnswers(func(merge func(any) error) error {
		if err := merge(map[string]any{"title": "Extra", "type": 1}); err != nil {
			return err
		}
		return merge(nil)
	}); err == nil {
		t.Fatal("expected a malformed question error")
	}
	want := answerBank{"Empty": {}, "Q": {"A": {}, "B": {}}, "New": {"C": {}}}
	fresh, err := (&Client{}).loadAnswers(false)
	if err != nil || !reflect.DeepEqual(fresh, want) || !reflect.DeepEqual(client.answers.bank, fresh) {
		t.Fatalf("cached %v, fresh %v, err %v", client.answers.bank, fresh, err)
	}
	stamp := time.Unix(1000, 0)
	if err := os.Chtimes(paths.AnswerPath, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	if err := client.syncAnswers(emptyHistory); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(paths.AnswerPath); err != nil || !info.ModTime().Equal(stamp) {
		t.Fatalf("unchanged file rewritten, stat = %v, err = %v", info, err)
	}
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got, err := client.loadAnswers(false)
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Errorf("concurrent load returned %v, %v", got, err)
			}
		}()
	}
	wg.Wait()
	if err := os.WriteFile(paths.AnswerPath, []byte(`{"External":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := client.syncAnswers(emptyHistory); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(client.answers.bank, answerBank{"External": {}}) {
		t.Fatalf("cache after external update = %v", client.answers.bank)
	}
}

func BenchmarkLoadAnswers(b *testing.B) {
	setupAnswerPaths(b)
	data, err := os.ReadFile(filepath.Join("..", "..", "answer", "answer.json"))
	if err != nil {
		b.Fatal(err)
	}
	assets.Answers = string(data)
	if err := os.MkdirAll(filepath.Dir(paths.AnswerPath), 0o755); err != nil {
		b.Fatal(err)
	}
	if err := os.WriteFile(paths.AnswerPath, data, 0o600); err != nil {
		b.Fatal(err)
	}
	load := func(b *testing.B, c *Client) {
		bank, err := c.loadAnswers(false)
		if err != nil || len(bank) == 0 {
			b.Fatalf("loaded %d questions, err = %v", len(bank), err)
		}
	}
	b.Run("First", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			load(b, &Client{})
		}
	})
	repeat := func(b *testing.B) {
		c := &Client{}
		load(b, c)
		b.ReportAllocs()
		for b.Loop() {
			load(b, c)
		}
	}
	b.Run("RepeatFile", repeat)
	if err := os.Remove(paths.AnswerPath); err != nil {
		b.Fatal(err)
	}
	b.Run("RepeatEmbedded", repeat)
}

func BenchmarkAnswerSyncEmptyHistory(b *testing.B) {
	setupAnswerPaths(b)
	data, err := os.ReadFile(filepath.Join("..", "..", "answer", "answer.json"))
	if err != nil {
		b.Fatal(err)
	}
	assets.Answers = string(data)
	emptyHistory := func(func(any) error) error { return nil }
	c := &Client{log: logx.System()}
	if err := c.syncAnswers(emptyHistory); err != nil {
		b.Fatal(err)
	}
	if len(c.answers.bank) == 0 {
		b.Fatal("empty answer bank")
	}
	b.ReportAllocs()
	for b.Loop() {
		if err := c.syncAnswers(emptyHistory); err != nil {
			b.Fatal(err)
		}
	}
}
