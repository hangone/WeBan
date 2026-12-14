package client

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"os"
	"testing"

	"github.com/hangone/WeBan/internal/logx"
)

func mergeOffline(pairs []answerPair, questions []any) (map[string]*normQ, error) {
	bank, err := normalizeAnswers(pairs)
	if err != nil {
		return nil, err
	}
	c := &Client{log: logx.System()}
	for _, question := range questions {
		if err := mergeServerQuestion(c, bank, question); err != nil {
			return nil, err
		}
	}
	return bank.byTitle()
}

func TestDecodeAnswersInvalidBank(t *testing.T) {
	for _, input := range []string{`{}`, `null`, `[]`, `42`} {
		if pairs, err := decodeAnswers(input); err != nil || len(pairs) != 0 {
			t.Errorf("%s: got %v, %v, want empty bank", input, pairs, err)
		}
	}
	for _, input := range []string{`{"A":{}} {}`, `{"A":{},`, `[false`} {
		if pairs, err := decodeAnswers(input); err == nil || len(pairs) != 0 {
			t.Errorf("%s: got %v, %v, want decoding error", input, pairs, err)
		}
	}
}

func TestAnswerBankMerge(t *testing.T) {
	const local = `{
		"Q":null,
		"Q!!":{"type":9,"optionList":[{"content":"A!!","isCorrect":true},{"content":"B","isCorrect":0}]},
		"Q":{"type":1,"optionList":[{"content":"C","isCorrect":false},{"content":"A。","isCorrect":0}]},
		"R?":{"type":2,"optionList":[{"content":"X","isCorrect":true}]},
		"Empty":{}
	}`
	const incoming = `[
		{"title":"R","type":3,"optionList":[{"content":"X!!","isCorrect":1},{"content":"<&Y>","isCorrect":false},{"content":"Y","isCorrect":true}]},
		{"title":"New","type":4,"optionList":[{"content":"D!!","isCorrect":0},{"content":"E","isCorrect":0},{"content":"D","isCorrect":true}]},
		{"title":"Again","type":5,"optionList":[{"content":"D!!","isCorrect":1},{"content":"E","isCorrect":0},{"content":"D","isCorrect":0}]},
		{"title":"Again?","type":6,"optionList":[{"content":"F","isCorrect":null}]}
	]`
	const expected = `{
		"Again?":{"optionList":[{"content":"D","isCorrect":0},{"content":"E","isCorrect":0},{"content":"F","isCorrect":null}],"type":6},
		"Empty":{"optionList":[],"type":null},
		"New":{"optionList":[{"content":"D!!","isCorrect":1},{"content":"E","isCorrect":0}],"type":4},
		"Q!!":{"optionList":[{"content":"C","isCorrect":false},{"content":"A!!","isCorrect":1},{"content":"B","isCorrect":0}],"type":1},
		"R":{"optionList":[{"content":"X!!","isCorrect":true},{"content":"<&Y>","isCorrect":1}],"type":3}
	}`
	var want bytes.Buffer
	if err := json.Indent(&want, []byte(expected), "", "  "); err != nil {
		t.Fatal(err)
	}
	want.WriteByte('\n')
	pairs, err := decodeAnswers(local)
	if err != nil {
		t.Fatal(err)
	}
	var questions []any
	if err := json.Unmarshal([]byte(incoming), &questions); err != nil {
		t.Fatal(err)
	}
	bank, err := mergeOffline(pairs, questions)
	if err != nil {
		t.Fatal(err)
	}
	got, err := marshalAnswerBank(bank)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want.Bytes()) {
		t.Fatalf("got %s\nwant %s", got, want.Bytes())
	}
}

func TestAnswerBankMergeErrors(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{`[{"title":"Q","optionList":[{"content":null}]}]`, "'isCorrect'"},
		{`[{"title":"Q","optionList":[{"content":null,"isCorrect":0}]}]`, "'type'"},
		{`[{"title":"Q","type":1,"optionList":[{"content":null,"isCorrect":0}]}]`, "'NoneType' object is not iterable"},
		{`[{"title":"Q","type":1,"optionList":[{"content":42,"isCorrect":0}]},{}]`, "'title'"},
		{`[{"title":"Q","type":1,"optionList":[{"content":42,"isCorrect":0}]},{"title":"Q"}]`, "'float64' object is not iterable"},
		{`[{"title":"Q","type":1},{"title":"Q","optionList":[{"content":null}]}]`, "'NoneType' object is not iterable"},
	} {
		var questions []any
		if err := json.Unmarshal([]byte(tc.input), &questions); err != nil {
			t.Fatal(err)
		}
		if _, err := mergeOffline(nil, questions); err == nil || err.Error() != tc.want {
			t.Errorf("%s: got %v, want %s", tc.input, err, tc.want)
		}
	}
}

func BenchmarkAnswerBankMerge(b *testing.B) {
	data, err := os.ReadFile("../../answer/answer.json")
	if err != nil {
		b.Fatal(err)
	}
	text := string(data)
	pairs, err := decodeAnswers(text)
	if err != nil || len(pairs) == 0 {
		b.Fatalf("decode %d pairs: %v", len(pairs), err)
	}
	questions := []any{
		map[string]any{"title": pairs[0].key, "type": 1, "optionList": pairs[0].val.(map[string]any)["optionList"]},
		map[string]any{"title": "offline_fixture", "type": 1, "optionList": []any{map[string]any{"content": "A", "isCorrect": true}}},
	}
	bank, err := mergeOffline(pairs, questions)
	if err != nil {
		b.Fatal(err)
	}
	body, err := marshalAnswerBank(bank)
	if err != nil {
		b.Fatal(err)
	}
	b.Logf("pairs=%d output=%d hash=%x", len(pairs), len(bank), sha256.Sum256(body))
	b.Run("Decoded", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := mergeOffline(pairs, questions); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("JSON", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			decoded, err := decodeAnswers(text)
			if err != nil {
				b.Fatal(err)
			}
			bank, err := mergeOffline(decoded, questions)
			if err != nil {
				b.Fatal(err)
			}
			if _, err := marshalAnswerBank(bank); err != nil {
				b.Fatal(err)
			}
		}
	})
}
