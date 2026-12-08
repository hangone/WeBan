package client

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/hangone/WeBan/internal/assets"
	"github.com/hangone/WeBan/internal/course"
	"github.com/hangone/WeBan/internal/logx"
	"github.com/hangone/WeBan/internal/paths"
)

func TestLoadAnswersUsesEmbeddedBankAndExternalOverrides(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", "build", "client-bank-tests"))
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
}
