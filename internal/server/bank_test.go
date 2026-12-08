package server

import (
	"os"
	"path/filepath"
	"testing"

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
