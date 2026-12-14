package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/hangone/WeBan/internal/paths"
)

func BenchmarkAnswerBankMatch200(b *testing.B) {
	dir := b.TempDir()
	root, answer, bundle := paths.RootAnswerPath, paths.AnswerPath, paths.BundleAnswerPath
	b.Cleanup(func() {
		paths.RootAnswerPath, paths.AnswerPath, paths.BundleAnswerPath = root, answer, bundle
		bank = answerBank{}
	})
	paths.RootAnswerPath = filepath.Join(dir, "root.json")
	paths.AnswerPath = filepath.Join(dir, "answer.json")
	paths.BundleAnswerPath = filepath.Join(dir, "bundle.json")
	bank.setPath(paths.BundleAnswerPath)
	entries := make(map[string]any)
	items := make([]any, 200)
	for i := range items {
		title := fmt.Sprintf("第%d题，图书馆的开放时间是几点？", i)
		if i%10 != 0 {
			entries[title] = map[string]any{"type": 2, "optionList": []any{
				map[string]any{"content": "周末上午九点", "isCorrect": 1},
				map[string]any{"content": "工作日上午八点", "isCorrect": true},
			}}
		}
		items[i] = map[string]any{
			"id": json.Number(strconv.Itoa(i)), "title": "【" + title + "】",
			"optionList": []any{
				map[string]any{"content": "每天上午十点"},
				map[string]any{"content": "工作日 上午八点"},
				map[string]any{"content": "每天下午一点"},
				map[string]any{"content": "周末上午九点开始"},
			},
		}
	}
	raw, err := json.Marshal(entries)
	if err != nil {
		b.Fatal(err)
	}
	if err := os.WriteFile(paths.AnswerPath, raw, 0o600); err != nil {
		b.Fatal(err)
	}
	body := map[string]any{"items": items}
	_, result, err := handleMatch(body)
	if err != nil || bytes.Count(result.(rawMsg).raw, []byte(`"indexes":[1,3]`)) != len(entries) {
		b.Fatalf("unexpected matches, err = %v", err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, _, err := handleMatch(body); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkAnswerBankNormalize(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		normalize("【第１２３题】 图书馆Ａ区的 开放时间是几点？（周一至周五）")
	}
}
