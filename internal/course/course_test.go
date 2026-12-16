package course

import (
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/hangone/WeBan/internal/errs"
)

func TestCleanText(t *testing.T) {
	cases := []struct{ in, out string }{
		{"以下说法正确的是（）", "以下说法正确的是"},
		{"Hello, 世界!", "Hello世界"},
		{"a_b-c 1", "a_bc1"},
		{"½Ⅳ‿éＡ", "½ⅣéＡ"},
		{"《测试》123_abc", "测试123_abc"},
	}
	for _, c := range cases {
		if got := CleanText(c.in); got != c.out {
			t.Errorf("CleanText(%q)=%q want %q", c.in, got, c.out)
		}
	}
}

func TestSourceStr(t *testing.T) {
	cases := []struct {
		q    url.Values
		want string
	}{
		{url.Values{}, "PROTEUS"},
		{url.Values{"lyra": {"lyra"}}, "LYRA"},
		{url.Values{"weiban": {"nope"}, "lyra": {"lyra"}}, "LYRA"},
		{url.Values{"weiban": {"weiban"}}, "WEIBAN"},
		{url.Values{"weiban": {"weiban"}, "source": {"moon"}}, "MOON"},
		{url.Values{"weiban": {"weiban"}, "source": {"sun"}}, "WEIBAN"},
	}
	for _, c := range cases {
		if got := SourceStr(c.q); got != c.want {
			t.Errorf("SourceStr(%v)=%s want %s", c.q, got, c.want)
		}
	}
}

func TestExtractMap(t *testing.T) {
	content := "var x=1; const nonstrMap = new Map([[1, \"ab\"], [2, 'cd']]); const pageIdMap = new Map([[9, \"no\"]]);"
	got := ExtractMap(content)
	if got[1] != "ab" || got[2] != "cd" || len(got) != 2 {
		t.Fatalf("nonstrMap %#v", got)
	}
	only := ExtractMap("let pageIdMap=new Map([[3,'zz']]);")
	if only[3] != "zz" || len(only) != 1 {
		t.Fatalf("pageIdMap %#v", only)
	}
	any := ExtractMap("x = new Map([[8, 'q']]);")
	if any[8] != "q" {
		t.Fatalf("any %#v", any)
	}
	if len(ExtractMap("no map")) != 0 {
		t.Fatal("empty")
	}
}

func TestCountNavPages(t *testing.T) {
	html := `<section class="page-item page-start"></section>
<section class="page-item page-1"><p>a</p></section>
<section class="page-item page-2 page-end"></section>
<section class="page-item btn-next-prev"></section>
<section class="page-item page-3">
<i data-all-answer="z"></i>
</section>`
	nav, questions := CountNavPages(html)
	if nav != 3 || questions != 1 {
		t.Fatalf("nav=%d questions=%d", nav, questions)
	}
}

func TestCheckExam(t *testing.T) {
	if !CheckExam("saveExamQuestion(1)") || !CheckExam("listQuestions()") {
		t.Fatal("true")
	}
	if CheckExam("finishWxCourse()") {
		t.Fatal("false")
	}
}

func TestStripJSComments(t *testing.T) {
	in := "var a = \"/* not comment */\"; // real\nvar b = \"{\"; /* { } */\nvar c = 1;"
	want := "var a = \"/* not comment */\";  \nvar b = \"{\";  \nvar c = 1;"
	if got := StripJSComments(in); got != want {
		t.Fatalf("got %q", got)
	}
}

func TestExpandCoursePages(t *testing.T) {
	html := `<div><script>var x=1;</script><section class="page-item page-0 wrap"><p>head</p></section><section class="page-item page-end"></section></div>`
	script := "var html = \"\";\nfunction build() {\n  for (let i = 1; i <= 2; i++) {\n    html += `<section class=\"page-item page-${i}\"></section>`;\n  }\n  $(\".wrap\").after(html);\n}\nbuild();\n"
	got, err := ExpandCoursePages(html, script)
	if err != nil {
		t.Fatal(err)
	}
	want := `<div><section class="page-item page-0 wrap"><p>head</p></section><section class="page-item page-1"></section><section class="page-item page-2"></section><section class="page-item page-end"></section></div>`
	if got != want {
		t.Fatalf("got %s", got)
	}
}

func TestQuestionTraceFlow(t *testing.T) {
	html := `<section class="page-item page-5"><a class="btn-next"></a></section><section class="page-item page-6"><a class="btn-next"></a></section><section class="page-item page-7 page-reciprocal"></section>`
	script := "\nsaveExamQuestion(1).then(function(){\n  var s = \"}\";\n  callApinext(\"next\", 2);\n  if (atsum >= Examnum) {\n    $(\".page-5\").addClass(\"page-active\");\n  }\n});\n"
	per, after, err := QuestionTraceFlow(html, script)
	if err != nil || per != 1 || after != 2 {
		t.Fatalf("per=%d after=%d err=%v", per, after, err)
	}
	_, _, err = QuestionTraceFlow(`<section class="page-item page-5"><a class="btn-next"></a></section>`, script)
	if err == nil || err.Error() != "题目返回正文后的轨迹路径无法完整解析，跳过本门课程" {
		t.Fatalf("err=%v", err)
	}
}

func TestCompletionTiming(t *testing.T) {
	script := "\nsetTimeout(function(){\n  finishWxCourse();\n}, 1500);\n"
	first, delay, ok := CompletionTiming(script, nil)
	if !ok || first || delay != 1.5 {
		t.Fatalf("nil has %v %v %v", first, delay, ok)
	}
	has := true
	first, delay, ok = CompletionTiming(script, &has)
	if !ok || first || delay != 1.5 {
		t.Fatalf("true has %v %v %v", first, delay, ok)
	}
	script = "\nfinishWxCourse();\ncallApinext(\"next\", 1);\n"
	first, delay, ok = CompletionTiming(script, nil)
	if !ok || !first || delay != 0 {
		t.Fatalf("finish first %v %v %v", first, delay, ok)
	}
	if _, _, ok = CompletionTiming("var x=1;", nil); ok {
		t.Fatal("none")
	}
	first, delay, ok = CompletionTiming("setTimeout(() => finishWxCourse(), 2000);", nil)
	if !ok || first || delay != 2 {
		t.Fatalf("arrow %v %v %v", first, delay, ok)
	}
	first, delay, ok = CompletionTiming("\nsetTimeout(() => finishWxCourse(), 200);\nsetTimeout(() => finishWxCourse(), 1e3);\n", nil)
	if !ok || first || delay != 1 {
		t.Fatalf("multi timer %v %v %v", first, delay, ok)
	}
	_, _, ok = CompletionTiming("\nsetTimeout(() => finishWxCourse(), 200);\nfinishWxCourse();\ncallApinext(\"next\", 1);\n", nil)
	if ok {
		t.Fatal("mixed timing accepted")
	}
}

func TestDynamicCourseSteps(t *testing.T) {
	html := `<section class="page-item page-1"><a class="btn-go"></a></section>`
	script := "\n$(\".btn-go\").click(function(){\n  callApinext(\"next\", 2);\n  callApinext(\"next\", 2);\n});\ncallApinext(\"next\", 1);\n"
	mid, fin, ok, err := DynamicCourseSteps(html, script, false, 2)
	if err != nil || !ok || mid != 2 || fin != 3 {
		t.Fatalf("direct %d %d %v %v", mid, fin, ok, err)
	}
	html = `
<section class="page-item page-start"><a class="btn-start"></a></section>
<section class="page-item page-1"><a class="btn-next"></a></section>
<section class="page-item page-2"><a class="btn-next"></a></section>
<section class="page-item page-3 page-reciprocal"><a class="btn-next"></a></section>
`
	script = `
function BtnFn(Btn, a, b) {
  if (Btn == ".btn-start") {
    callApinext("next", 2);
  } else if (Btn == ".btn-ce") {
    callApinext("next", 2);
    callApinext("prev", 2);
  } else {
    callApinext("next", 2);
  }
}
BtnFn(".btn-start", ".page-start", ".page-1");
BtnFn(".btn-next", ".page-1", ".page-2");
BtnFn(".btn-next", ".page-2", ".page-3");
$(".page-3").addClass("page-reciprocal");
`
	mid, fin, ok, err = DynamicCourseSteps(html, script, false, 2)
	if err != nil || !ok || mid != 5 || fin != 6 {
		t.Fatalf("btnfn %d %d %v %v", mid, fin, ok, err)
	}
	if _, _, ok, err = DynamicCourseSteps("<div></div>", "var x=1;", false, 2); ok || err != nil {
		t.Fatalf("none ok=%v err=%v", ok, err)
	}

	html = "<section class=\"page-item page-1\"></section>\n<section class=\"page-item page-2\"></section>\n<section class=\"page-item page-3\"></section>\n<div class=\"btn-next-prev\"></div>"
	script = "\n$(\".page-active\").next().addClass(\"page-active\");\n$(\".page-3\").addClass(\"page-reciprocal\");\n"
	mid, fin, ok, err = DynamicCourseSteps(html, script, false, 2)
	if err != nil || !ok || mid != 3 || fin != 4 {
		t.Fatalf("numeric %d %d %v %v", mid, fin, ok, err)
	}
	html = "<section class=\"page-item page-1\"></section><div class=\"btn-next-prev\"></div>"
	script = "\n$(\".page-active\").next().addClass(\"page-active\");\nfunction getQuestions() {}\n$(\".page-9\").after('x');\n"
	_, _, ok, err = DynamicCourseSteps(html, script, true, 2)
	if ok || err != nil {
		t.Fatalf("missing endpoint ok=%v err=%v", ok, err)
	}

	html = `
<section class="page-item page-start"></section>
<section class="page-item page-1"><video id="v1"></video><a class="btn-next"></a></section>
<section class="page-item page-2"><a class="btn-next"></a></section>
<section class="page-item page-3 page-reciprocal"><a class="btn-next"></a></section>
`
	script = `
function Hlsplay(id) {
  player.on("ended", function() {
    $(".page-3").addClass("page-active");
  });
}
Hlsplay("v1");
function BtnFn(Btn, a, b) {
  if (Btn == ".btn-start") {
    callApinext("next", 2);
  } else {
    callApinext("next", 2);
  }
}
BtnFn(".btn-start", ".page-start", ".page-1");
$(".page-3").addClass("page-reciprocal");
`
	mid, fin, ok, err = DynamicCourseSteps(html, script, false, 2)
	if err != nil || !ok || mid != 1 || fin != 2 {
		t.Fatalf("video %d %d %v %v", mid, fin, ok, err)
	}

	html = `<section class="page-item page-1"><a class="btn-x"></a></section>`
	script = `
var s=".page-start-btn";
$(".btn-x").click(function(){
  callApinext("next", 2);
});
document.querySelector(s).addEventListener("click", function(){
  function(){ callApinext("next", 2); }
  callApinext("next", 2);
  callApinext("next", 2);
});
callApinext("next", 1);
`
	mid, fin, ok, err = DynamicCourseSteps(html, script, false, 2)
	if err != nil || !ok || mid != 3 || fin != 4 {
		t.Fatalf("nested %d %d %v %v", mid, fin, ok, err)
	}

	html = `
<section class="page-item page-1"><a class="go btn-next"></a></section>
<section class="page-item page-2 page-reciprocal"></section>
<div class="btn-next-prev"></div>
`
	script = `
if (examQuestionList.length > 0) {
  $(".go").removeClass("btn-next");
} else {
  $(".go").removeClass("btn-next");
}
$(".page-active").next().addClass("page-active");
$(".page-2").addClass("page-reciprocal");
`
	mid, fin, ok, err = DynamicCourseSteps(html, script, false, 2)
	if err != nil || !ok || mid != 2 || fin != 3 {
		t.Fatalf("strip false %d %d %v %v", mid, fin, ok, err)
	}
	mid, fin, ok, err = DynamicCourseSteps(html, script, true, 2)
	if err != nil || !ok || mid != 3 || fin != 4 {
		t.Fatalf("strip true %d %d %v %v", mid, fin, ok, err)
	}

	html = `
<section class="page-item page-start"></section>
<section class="page-item page-1"><a class="btn-next"></a><a class="opt"></a></section>
<section class="page-item page-2 page-reciprocal"></section>
`
	script = `
function slFn(a) {
  if (arr.uniq().sort().toString() == arrItem.sort().toString()) {
    callApinext("next", 2);
  } else {
    callApinext("prev", 2);
  }
}
slFn(".opt");
slFn(".opt");
function BtnFn(Btn, a, b) {
  if (Btn == ".btn-start") { callApinext("next", 2); }
  else { callApinext("next", 2); }
}
BtnFn(".btn-start", ".page-start", ".page-1");
$(".page-2").addClass("page-reciprocal");
$(".btn-at").each(function(){ callApinext("next", 2); });
`
	mid, fin, ok, err = DynamicCourseSteps(html, script, false, 2)
	if err != nil || !ok || mid != 5 || fin != 6 {
		t.Fatalf("slFn %d %d %v %v", mid, fin, ok, err)
	}
}

type fakeFetch struct {
	status int
	body   []byte
	err    error
	reqs   []Request
	files  map[string][]byte
}

func (f *fakeFetch) Get(req Request) (int, []byte, error) {
	f.reqs = append(f.reqs, req)
	if f.err != nil {
		return 0, nil, f.err
	}
	if f.files != nil {
		u := req.URL
		if i := strings.IndexByte(u, '?'); i >= 0 {
			u = u[:i]
		}
		body, ok := f.files[u]
		if !ok {
			return 404, nil, nil
		}
		if req.Header != nil {
			if rng, ok := req.Header["Range"]; ok {
				var start, end int
				if _, err := fmtSscanf(rng, "bytes=%d-%d", &start, &end); err == nil {
					if start < 0 {
						start = 0
					}
					if end >= len(body) {
						end = len(body) - 1
					}
					if start > len(body) {
						start = len(body)
						end = len(body) - 1
					}
					if end < start {
						return 206, nil, nil
					}
					return 206, body[start : end+1], nil
				}
			}
		}
		return 200, body, nil
	}
	return f.status, f.body, nil
}

func fmtSscanf(s, format string, a, b *int) (int, error) {
	return sscanf2(s, a, b)
}

func sscanf2(s string, a, b *int) (int, error) {
	if !strings.HasPrefix(s, "bytes=") {
		return 0, errors.New("range")
	}
	rest := s[len("bytes="):]
	parts := strings.Split(rest, "-")
	if len(parts) != 2 {
		return 0, errors.New("range")
	}
	var err error
	*a, err = atoi(parts[0])
	if err != nil {
		return 0, err
	}
	*b, err = atoi(parts[1])
	if err != nil {
		return 0, err
	}
	return 2, nil
}

func atoi(s string) (int, error) {
	n := 0
	if s == "" {
		return 0, errors.New("empty")
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, errors.New("nan")
		}
		n = n*10 + int(c-'0')
	}
	return n, nil
}

func TestFetchText(t *testing.T) {
	f := &fakeFetch{status: 200, body: []byte(" <ok> ")}
	got, err := FetchText(f, "https://cdn.example/a.js", "https://course.example/play")
	if err != nil || got != " <ok> " {
		t.Fatalf("got %q %v", got, err)
	}
	req := f.reqs[0]
	if req.Timeout != 10*time.Second || req.Header["Referer"] != "https://course.example/play" {
		t.Fatalf("req %#v", req)
	}
	for _, drop := range []string{"X-Token", "Origin", "Content-Type"} {
		if !containsStr(req.Drop, drop) {
			t.Fatalf("drop %v", req.Drop)
		}
	}
	f = &fakeFetch{status: 701, body: []byte("no")}
	_, err = FetchText(f, "https://cdn.example/a.js", "")
	var blocked *errs.AccountBlocked
	if !errors.As(err, &blocked) || blocked.Message != "课程资源请求被限制，已停止当前账号" {
		t.Fatalf("blocked %v", err)
	}
	f = &fakeFetch{status: 404, body: []byte("x")}
	_, err = FetchText(f, "https://cdn.example/a.js", "")
	if err == nil || err.Error() != "课程资源读取失败（HTTP 404），跳过本门课程" {
		t.Fatalf("404 %v", err)
	}
	f = &fakeFetch{status: 200, body: []byte("  \n")}
	_, err = FetchText(f, "https://cdn.example/a.js", "")
	if err == nil || err.Error() != "课程资源读取失败（HTTP 200），跳过本门课程" {
		t.Fatalf("blank %v", err)
	}
}

func TestFetchVideoDuration(t *testing.T) {
	f := &fakeFetch{files: map[string][]byte{
		"https://cdn.example/a.m3u8": []byte("#EXTM3U\n#EXTINF:1.5,\nseg1\n#EXTINF:2,\nseg2\n"),
	}}
	if got := FetchVideoDuration(f, "https://cdn.example/a.m3u8"); got != 3.5 {
		t.Fatalf("m3u8 %v", got)
	}
	f = &fakeFetch{files: map[string][]byte{
		"https://cdn.example/master.m3u8": []byte("#EXTM3U\n#EXT-X-STREAM-INF:BANDWIDTH=1000\nhi.m3u8\n"),
		"https://cdn.example/hi.m3u8":     []byte("#EXTINF:4\nseg\n"),
	}}
	if got := FetchVideoDuration(f, "https://cdn.example/master.m3u8?x=1"); got != 4 {
		t.Fatalf("variant %v reqs %#v", got, f.reqs)
	}
	f = &fakeFetch{err: errors.New("dial")}
	if got := FetchVideoDuration(f, "https://cdn.example/a.m3u8"); got != 0 {
		t.Fatalf("net %v", got)
	}
	mp4 := sampleMP4()
	f = &fakeFetch{files: map[string][]byte{"https://cdn.example/a.mp4": mp4}}
	if got := FetchVideoDuration(f, "https://cdn.example/a.mp4"); got != 5 {
		t.Fatalf("mp4 %v", got)
	}
}

func sampleMP4() []byte {
	payload := make([]byte, 28)
	payload[0] = 0
	putU32(payload[12:16], 1000)
	putU32(payload[16:20], 5000)
	mvhd := box("mvhd", payload)
	return box("moov", mvhd)
}

func box(kind string, payload []byte) []byte {
	out := make([]byte, 8+len(payload))
	putU32(out[:4], uint32(len(out)))
	copy(out[4:8], kind)
	copy(out[8:], payload)
	return out
}

func putU32(b []byte, n uint32) {
	b[0] = byte(n >> 24)
	b[1] = byte(n >> 16)
	b[2] = byte(n >> 8)
	b[3] = byte(n)
}
