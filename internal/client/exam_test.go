package client

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hangone/WeBan/internal/api"
	"github.com/hangone/WeBan/internal/logx"
)

func TestParseExamTime(t *testing.T) {
	valid := []struct {
		spec        string
		base, upper int
	}{
		{"3", 3, 0},
		{"3,3", 3, 3},
		{" 5 , 2 ", 5, 2},
		{"0,0", 0, 0},
	}
	for _, test := range valid {
		base, upper, err := parseExamTime(test.spec)
		if err != nil {
			t.Fatalf("parseExamTime(%q) error: %v", test.spec, err)
		}
		if base != test.base || upper != test.upper {
			t.Fatalf("parseExamTime(%q) = %d,%d want %d,%d", test.spec, base, upper, test.base, test.upper)
		}
	}
	for _, spec := range []string{"", " ", "3,3,3", "-1", "3,-1", "a", "3,", ",3", "3,3,", "3,a"} {
		if _, _, err := parseExamTime(spec); err == nil {
			t.Errorf("parseExamTime(%q) accepted invalid input", spec)
		}
	}
}

func TestParseStudyTime(t *testing.T) {
	base, upper, err := parseStudyTime("20,10")
	if err != nil || base != 20 || upper != 10 {
		t.Fatalf("parseStudyTime(20,10) = %d,%d,%v", base, upper, err)
	}
	base, upper, err = parseStudyTime("15")
	if err != nil || base != 15 || upper != 0 {
		t.Fatalf("parseStudyTime(15) = %d,%d,%v", base, upper, err)
	}
	for _, spec := range []string{"", "-1", "1,-2", "a,b", "1,2,3"} {
		if _, _, err := parseStudyTime(spec); err == nil {
			t.Errorf("parseStudyTime(%q) accepted invalid input", spec)
		}
	}
}

func TestAIOnEnable(t *testing.T) {
	cases := []struct {
		cfg  map[string]any
		want bool
	}{
		{map[string]any{"enable": true}, true},
		{map[string]any{"enable": "true"}, true},
		{map[string]any{"enable": "TRUE"}, true},
		{map[string]any{"enable": "yes"}, true},
		{map[string]any{"enable": "1"}, true},
		{map[string]any{"enable": 1}, true},
		{map[string]any{"enable": float64(1)}, true},
		{map[string]any{"enable": false}, false},
		{map[string]any{"enable": "false"}, false},
		{map[string]any{"enable": "0"}, false},
		{map[string]any{"enable": 0}, false},
		{map[string]any{}, false},
		{map[string]any{"enable": nil}, false},
		{nil, false},
	}
	for _, test := range cases {
		if got := aiOn(test.cfg); got != test.want {
			t.Errorf("aiOn(%#v) = %v want %v", test.cfg, got, test.want)
		}
	}
}

func TestPostAINoPlatformToken(t *testing.T) {
	var xTokens, auths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		xTokens = append(xTokens, r.Header.Get("X-Token"))
		auths = append(auths, r.Header.Get("Authorization"))
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []any{map[string]any{"message": map[string]any{"content": `{"answers":[1]}`}}},
		})
	}))
	defer srv.Close()
	c := &Client{
		api: api.New("", "", map[string]any{"token": "platform-secret", "userId": "u1"}, false, logx.System()),
		log: logx.System(),
	}
	if _, err := c.postAI(srv.URL, "ai-key", []byte(`{}`), 5); err != nil {
		t.Fatal(err)
	}
	if len(xTokens) != 1 || xTokens[0] != "" {
		t.Fatalf("X-Token = %#v, want empty", xTokens)
	}
	if len(auths) != 1 || auths[0] != "Bearer ai-key" {
		t.Fatalf("Authorization = %#v", auths)
	}
}

func TestBankOptionIDsZeroMatch(t *testing.T) {
	q := map[string]any{
		"title": "测试题",
		"optionList": []any{
			map[string]any{"id": "1", "content": "选项 A"},
			map[string]any{"id": "2", "content": "选项 B"},
		},
	}
	ids, err := bankOptionIDs(q, map[string]struct{}{"选项 C": {}})
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 0 {
		t.Fatalf("zero-match ids = %#v", ids)
	}
	ids, err = bankOptionIDs(q, map[string]struct{}{"选项B": {}})
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 1 || ids[0] != "2" {
		t.Fatalf("matched ids = %#v", ids)
	}
}

func TestDetailIsNumericAndString(t *testing.T) {
	if !detailIs(map[string]any{"detailCode": "14"}, "14") {
		t.Fatal("string detailCode")
	}
	if !detailIs(map[string]any{"detailCode": float64(14)}, "14") {
		t.Fatal("float detailCode")
	}
	if !detailIs(map[string]any{"detailCode": 14}, "14") {
		t.Fatal("int detailCode")
	}
	if detailIs(map[string]any{"detailCode": float64(15)}, "14") {
		t.Fatal("mismatched detailCode")
	}
	if detailIs(map[string]any{"detailCode": nil}, "14") {
		t.Fatal("nil detailCode")
	}
}

func TestIsRightOKStringOne(t *testing.T) {
	for _, v := range []any{float64(1), 1, int64(1), "1", true} {
		if !isRightOK(v) {
			t.Errorf("isRightOK(%#v) = false", v)
		}
		if !isCorrect1(v) {
			t.Errorf("isCorrect1(%#v) = false", v)
		}
	}
	for _, v := range []any{float64(0), 0, "0", "true", "2", false, nil} {
		if isRightOK(v) {
			t.Errorf("isRightOK(%#v) = true", v)
		}
		if isCorrect1(v) {
			t.Errorf("isCorrect1(%#v) = true", v)
		}
	}
}
