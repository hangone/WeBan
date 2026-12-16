package client

import (
	"slices"
	"strings"
	"testing"

	"github.com/hangone/WeBan/internal/course"
)

const articleCourseHTML = `<section class="page-WH page-item page-start page-reciprocal article-scroll-container" id="articleScroll">
	<a href="javascript:;" class="base-an btn-base btn-next-end"></a>
</section>`

const articleCourseScript = `document.querySelector(".btn-next-end").addEventListener("click", function () { finishWxCourse(); })`

const singlePageDocumentHTML = `<div class="box">
	<h1>校内非机动车管理实施细则</h1>
	<p>正文段落。</p>
	<button id="backBtn">返回课程列表</button>
</div>`

const singlePageDocumentScript = `document.getElementById("backBtn").addEventListener("click", function () { finishWxCourse(); })`

const inlineQuestionCourseHTML = `<section class="page-WH page-item page-start"></section>
<section class="page-WH page-item page-aq00">
	<button class="base-an btn-base btn-aq"></button>
</section>`

const inlineQuestionCourseScript = `let answered = 12; finishWxCourse();`

const canvasCourseHTML = `<canvas id="canvas" width="800" height="1000"></canvas>`

const canvasCourseScript = `createjs.Ticker.setFPS(24); document.querySelector(".end").addEventListener("click", function () { finishWxCourse(); })`

func TestSinglePageCourseKind(t *testing.T) {
	tests := []struct {
		name     string
		html     string
		script   string
		nav      int
		hasVideo bool
		want     string
	}{
		{name: "article scroll", html: articleCourseHTML, script: articleCourseScript, want: "单页图文"},
		{name: "document", html: singlePageDocumentHTML, script: singlePageDocumentScript, want: "单页文档"},
		{name: "canvas", html: canvasCourseHTML, script: canvasCourseScript, want: "Canvas 动画"},
		{name: "inline questions", html: inlineQuestionCourseHTML, script: inlineQuestionCourseScript, nav: 1, want: "内联选择题"},
		{name: "paginated", html: articleCourseHTML, script: articleCourseScript, nav: 2},
		{name: "video", html: singlePageDocumentHTML + `<video src="lesson.mp4"></video>`, script: singlePageDocumentScript, hasVideo: true},
		{name: "document without finish", html: singlePageDocumentHTML, script: `document.getElementById("backBtn").click();`},
		{name: "canvas without runtime", html: canvasCourseHTML, script: `finishWxCourse();`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := singlePageCourseKind(tt.html, tt.script, tt.nav, tt.hasVideo); got != tt.want {
				t.Fatalf("singlePageCourseKind() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSinglePageCourseRequiresSingleNavigationPage(t *testing.T) {
	html := `<section class="page-WH page-item page-start"></section>` +
		`<section class="page-WH page-item page-1"></section>` +
		`<section class="page-WH page-item page-end"></section>`
	nav, _ := course.CountNavPages(html)
	if nav != 2 {
		t.Fatalf("nav = %d, want 2", nav)
	}
	if got := singlePageCourseKind(html, `finishWxCourse();`, nav, false); got != "" {
		t.Fatalf("paginated course kind = %q, want empty", got)
	}
}

func TestSinglePageDocumentRejectsInlineQuestionMarkers(t *testing.T) {
	if isSinglePageDocument(inlineQuestionCourseHTML, inlineQuestionCourseScript, 1, false) {
		t.Fatal("inline question course accepted as single page document")
	}
	if !isInlineQuestionCourse(inlineQuestionCourseHTML, inlineQuestionCourseScript, 1) {
		t.Fatal("inline question course not recognized")
	}
}

func TestSinglePageCourseKindRejectsVideoTag(t *testing.T) {
	html := singlePageDocumentHTML + `<video src="lesson.mp4"></video>`
	if got := singlePageCourseKind(html, singlePageDocumentScript, 0, false); got != "" {
		t.Fatalf("video course kind = %q, want empty", got)
	}
}

func TestSinglePageCourseKindRequiresFinishHook(t *testing.T) {
	script := strings.ReplaceAll(singlePageDocumentScript, "finishWxCourse", "finishCourse")
	if got := singlePageCourseKind(singlePageDocumentHTML, script, 0, false); got != "" {
		t.Fatalf("course without finishWxCourse kind = %q, want empty", got)
	}
}

func TestHasFinishCall(t *testing.T) {
	tests := []struct {
		name   string
		script string
		want   bool
	}{
		{
			name:   "function declaration",
			script: `function finishWxCourse(){}`,
			want:   false,
		},
		{
			name:   "function declaration with params",
			script: "function finishWxCourse(a, b) {\n\treturn a + b;\n}",
			want:   false,
		},
		{
			name:   "plain call",
			script: `finishWxCourse();`,
			want:   true,
		},
		{
			name:   "call without semicolon",
			script: `finishWxCourse()`,
			want:   true,
		},
		{
			name:   "call with spaces",
			script: `finishWxCourse ( )`,
			want:   true,
		},
		{
			name:   "call inside handler",
			script: `document.querySelector(".btn").addEventListener("click", function () { finishWxCourse(); });`,
			want:   true,
		},
		{
			name:   "declaration followed by call",
			script: `function finishWxCourse(){}; finishWxCourse();`,
			want:   true,
		},
		{
			name:   "reference only",
			script: `var finish = finishWxCourse;`,
			want:   false,
		},
		{
			name:   "empty",
			script: ``,
			want:   false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := hasFinishCall(tt.script); got != tt.want {
				t.Fatalf("hasFinishCall(%q) = %v, want %v", tt.script, got, tt.want)
			}
		})
	}
}

func TestExtractIframeVideos(t *testing.T) {
	tests := []struct {
		name       string
		html       string
		htmlURL    string
		wantVideos []string
		wantFound  bool
	}{
		{
			name:       "absolute iframe src",
			html:       `<iframe class="video_iframe" src="https://wkzy.mycourse.cn/video/videoPlayer.html?videoURL=A15002.mp4"></iframe>`,
			htmlURL:    "https://mcwk.mycourse.cn/course/A/A.html",
			wantVideos: []string{"https://wkzy.mycourse.cn/video/A15002.mp4"},
			wantFound:  true,
		},
		{
			name:       "relative root iframe src",
			html:       `<iframe src="/video/videoPlayer.html?videoURL=A15003.mp4"></iframe>`,
			htmlURL:    "https://mcwk.mycourse.cn/course/A/A.html",
			wantVideos: []string{"https://mcwk.mycourse.cn/video/A15003.mp4"},
			wantFound:  true,
		},
		{
			name:       "relative sibling iframe src",
			html:       `<iframe class="video_iframe" src="videoPlayer.html?videoURL=A15004.mp4"></iframe>`,
			htmlURL:    "https://wkzy.mycourse.cn/video/index.html",
			wantVideos: []string{"https://wkzy.mycourse.cn/video/A15004.mp4"},
			wantFound:  true,
		},
		{
			name:       "video_iframe class",
			html:       `<iframe class="video_iframe" src="/video/player.html?videoURL=A15005.mp4"></iframe>`,
			htmlURL:    "https://mcwk.mycourse.cn/course/A/A.html",
			wantVideos: []string{"https://mcwk.mycourse.cn/video/A15005.mp4"},
			wantFound:  true,
		},
		{
			name:       "absolute videoURL value",
			html:       `<iframe src="https://wkzy.mycourse.cn/video/videoPlayer.html?videoURL=https%3A%2F%2Fcdn.example.com%2Fv%2FA15006.mp4"></iframe>`,
			htmlURL:    "https://mcwk.mycourse.cn/course/A/A.html",
			wantVideos: []string{"https://cdn.example.com/v/A15006.mp4"},
			wantFound:  true,
		},
		{
			name:       "html escaped query",
			html:       `<iframe src="/video/videoPlayer.html?foo=1&amp;videoURL=A15007.mp4"></iframe>`,
			htmlURL:    "https://mcwk.mycourse.cn/course/A/A.html",
			wantVideos: []string{"https://mcwk.mycourse.cn/video/A15007.mp4"},
			wantFound:  true,
		},
		{
			name:       "case insensitive query key",
			html:       `<IFRAME SRC="/video/videoPlayer.html?videourl=A15008.mp4"></IFRAME>`,
			htmlURL:    "https://mcwk.mycourse.cn/course/A/A.html",
			wantVideos: []string{"https://mcwk.mycourse.cn/video/A15008.mp4"},
			wantFound:  true,
		},
		{
			name: "selects only video iframes",
			html: `<iframe src="https://example.com/embed?videoURL=A15009.mp4"></iframe>` +
				`<iframe class="video_iframe" src="/video/videoPlayer.html?videoURL=A15010.mp4"></iframe>` +
				`<iframe src="/video/videoPlayer.html"></iframe>`,
			htmlURL:    "https://mcwk.mycourse.cn/course/A/A.html",
			wantVideos: []string{"https://mcwk.mycourse.cn/video/A15010.mp4"},
			wantFound:  true,
		},
		{
			name:      "video iframe without src",
			html:      `<iframe class="video_iframe"></iframe>`,
			htmlURL:   "https://mcwk.mycourse.cn/course/A/A.html",
			wantFound: true,
		},
		{
			name:      "video iframe without videoURL",
			html:      `<iframe src="/video/videoPlayer.html"></iframe>`,
			htmlURL:   "https://mcwk.mycourse.cn/course/A/A.html",
			wantFound: true,
		},
		{
			name:      "video tag without iframe",
			html:      `<video src="/media/A15011.mp4"></video>`,
			htmlURL:   "https://mcwk.mycourse.cn/course/A/A.html",
			wantFound: false,
		},
		{
			name:      "non-video iframe",
			html:      `<iframe src="https://example.com/embed?videoURL=A15012.mp4"></iframe>`,
			htmlURL:   "https://mcwk.mycourse.cn/course/A/A.html",
			wantFound: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			videos, found := extractIframeVideos(tt.html, tt.htmlURL)
			if found != tt.wantFound {
				t.Fatalf("extractIframeVideos() found = %v, want %v", found, tt.wantFound)
			}
			if !slices.Equal(videos, tt.wantVideos) {
				t.Fatalf("extractIframeVideos() videos = %v, want %v", videos, tt.wantVideos)
			}
		})
	}
}

func TestHasVideoIframe(t *testing.T) {
	tests := []struct {
		name string
		html string
		want bool
	}{
		{
			name: "video_iframe class",
			html: `<iframe class="video_iframe" src="/embed"></iframe>`,
			want: true,
		},
		{
			name: "videoPlayer src",
			html: `<iframe src="/video/videoPlayer.html?videoURL=A15002.mp4"></iframe>`,
			want: true,
		},
		{
			name: "uppercase",
			html: `<IFRAME CLASS="VIDEO_IFRAME" SRC="/VIDEO/VIDEOPLAYER.HTML"></IFRAME>`,
			want: true,
		},
		{
			name: "plain iframe",
			html: `<iframe src="https://example.com/embed"></iframe>`,
			want: false,
		},
		{
			name: "video_iframe outside iframe",
			html: `<div class="video_iframe"></div>`,
			want: false,
		},
		{
			name: "video tag",
			html: `<video src="lesson.mp4"></video>`,
			want: false,
		},
		{
			name: "empty",
			html: ``,
			want: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := hasVideoIframe(tt.html); got != tt.want {
				t.Fatalf("hasVideoIframe(%q) = %v, want %v", tt.html, got, tt.want)
			}
		})
	}
}

func TestSinglePageCourseKindInlineQuestionsWithMultipleNav(t *testing.T) {
	for _, nav := range []int{2, 3, 5} {
		if got := singlePageCourseKind(inlineQuestionCourseHTML, inlineQuestionCourseScript, nav, false); got != "内联选择题" {
			t.Fatalf("nav=%d inline question kind = %q, want 内联选择题", nav, got)
		}
	}
}

func TestSinglePageCourseKindRejectsVideoIframe(t *testing.T) {
	iframe := `<iframe src="/video/videoPlayer.html?videoURL=A15002.mp4"></iframe>`
	if got := singlePageCourseKind(singlePageDocumentHTML+iframe, singlePageDocumentScript, 0, false); got != "" {
		t.Fatalf("document with video iframe kind = %q, want empty", got)
	}
	if got := singlePageCourseKind(inlineQuestionCourseHTML+iframe, inlineQuestionCourseScript, 2, false); got != "" {
		t.Fatalf("inline question with video iframe kind = %q, want empty", got)
	}
}

func TestSinglePageCourseKindDocumentFeatures(t *testing.T) {
	tests := []struct {
		name string
		html string
	}{
		{name: "article tag", html: `<article>正文</article>`},
		{name: "heading tag", html: `<h2>标题</h2>`},
		{name: "paragraph tag", html: `<p>正文</p>`},
		{name: "page-container class", html: `<div class="page-container">正文</div>`},
		{name: "backBtn id", html: `<button id="backBtn">返回</button>`},
		{name: "back-list class", html: `<a class="back-list">返回</a>`},
		{name: "back-btn class", html: `<button class="back-btn">返回</button>`},
		{name: "back class", html: `<div class="back">返回</div>`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := singlePageCourseKind(tt.html, singlePageDocumentScript, 0, false); got != "单页文档" {
				t.Fatalf("singlePageCourseKind() = %q, want 单页文档", got)
			}
		})
	}
}

func TestHasDocumentBody(t *testing.T) {
	tests := []struct {
		name string
		html string
		want bool
	}{
		{name: "article", html: `<article>正文</article>`, want: true},
		{name: "h1", html: `<h1>标题</h1>`, want: true},
		{name: "h6", html: `<h6>标题</h6>`, want: true},
		{name: "p", html: `<p>正文</p>`, want: true},
		{name: "page-container", html: `<div class="page-container"></div>`, want: true},
		{name: "article-scroll-container", html: `<div class="article-scroll-container"></div>`, want: true},
		{name: "backBtn id", html: `<button id="backBtn"></button>`, want: true},
		{name: "back class", html: `<div class="back"></div>`, want: true},
		{name: "back-list class", html: `<a class="back-list"></a>`, want: true},
		{name: "back-btn class", html: `<button class="back-btn"></button>`, want: true},
		{name: "uppercase heading", html: `<H1>标题</H1>`, want: true},
		{name: "plain text", html: `<div class="box">纯文本</div>`, want: false},
		{name: "canvas", html: `<canvas id="canvas"></canvas>`, want: false},
		{name: "video", html: `<video src="lesson.mp4"></video>`, want: false},
		{name: "iframe", html: `<iframe src="/video/videoPlayer.html"></iframe>`, want: false},
		{name: "empty", html: ``, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := hasDocumentBody(tt.html); got != tt.want {
				t.Fatalf("hasDocumentBody(%q) = %v, want %v", tt.html, got, tt.want)
			}
		})
	}
}

func TestShouldLoadScript(t *testing.T) {
	const coursePath = "/course/A16014/"
	tests := []struct {
		name       string
		scriptURL  string
		coursePath string
		want       bool
	}{
		{
			name:       "same directory",
			scriptURL:  "https://mcwk.mycourse.cn/course/A16014/A16014.js",
			coursePath: coursePath,
			want:       true,
		},
		{
			name:       "same directory subdir",
			scriptURL:  "https://mcwk.mycourse.cn/course/A16014/js/custom.js",
			coursePath: coursePath,
			want:       true,
		},
		{
			name:       "whitelist sdk",
			scriptURL:  "https://mcwk.mycourse.cn/js/sdk.js",
			coursePath: coursePath,
			want:       true,
		},
		{
			name:       "whitelist videoPageWx",
			scriptURL:  "https://wkzy.mycourse.cn/js/videoPageWx.js",
			coursePath: coursePath,
			want:       true,
		},
		{
			name:       "whitelist with query",
			scriptURL:  "https://mcwk.mycourse.cn/js/wx.js?v=2",
			coursePath: coursePath,
			want:       true,
		},
		{
			name:       "jquery min",
			scriptURL:  "https://mcwk.mycourse.cn/js/jquery.min.js",
			coursePath: coursePath,
			want:       false,
		},
		{
			name:       "jquery versioned",
			scriptURL:  "https://mcwk.mycourse.cn/js/jquery-3.6.0.min.js",
			coursePath: coursePath,
			want:       false,
		},
		{
			name:       "other js",
			scriptURL:  "https://mcwk.mycourse.cn/js/app.js",
			coursePath: coursePath,
			want:       false,
		},
		{
			name:       "external whitelist name",
			scriptURL:  "https://cdn.example.com/js/sdk.js",
			coursePath: coursePath,
			want:       false,
		},
		{
			name:       "non-js directory",
			scriptURL:  "https://mcwk.mycourse.cn/static/sdk.js",
			coursePath: coursePath,
			want:       false,
		},
		{
			name:       "external host same path",
			scriptURL:  "https://cdn.example.com/course/A16014/A16014.js",
			coursePath: coursePath,
			want:       false,
		},
		{
			name:       "malformed",
			scriptURL:  "://bad-url",
			coursePath: coursePath,
			want:       false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := shouldLoadScript(tt.scriptURL, tt.coursePath); got != tt.want {
				t.Fatalf("shouldLoadScript(%q, %q) = %v, want %v", tt.scriptURL, tt.coursePath, got, tt.want)
			}
		})
	}
}

func TestApinextResponseOK(t *testing.T) {
	tests := []struct {
		name string
		resp map[string]any
		want bool
	}{
		{
			name: "nil response",
			resp: nil,
			want: false,
		},
		{
			name: "success false bool",
			resp: map[string]any{"success": false},
			want: false,
		},
		{
			name: "success false string",
			resp: map[string]any{"success": "false"},
			want: false,
		},
		{
			name: "success zero number",
			resp: map[string]any{"success": float64(0)},
			want: false,
		},
		{
			name: "success false with code zero",
			resp: map[string]any{"success": false, "code": float64(0)},
			want: false,
		},
		{
			name: "success true without code",
			resp: map[string]any{"success": true},
			want: true,
		},
		{
			name: "success true string",
			resp: map[string]any{"success": "true", "code": float64(0)},
			want: true,
		},
		{
			name: "success one number",
			resp: map[string]any{"success": float64(1), "code": float64(0)},
			want: true,
		},
		{
			name: "empty map",
			resp: map[string]any{},
			want: true,
		},
		{
			name: "code nil",
			resp: map[string]any{"success": true, "code": nil},
			want: true,
		},
		{
			name: "code zero",
			resp: map[string]any{"success": true, "code": float64(0)},
			want: true,
		},
		{
			name: "code one",
			resp: map[string]any{"success": true, "code": float64(1)},
			want: true,
		},
		{
			name: "code 200",
			resp: map[string]any{"success": true, "code": float64(200)},
			want: true,
		},
		{
			name: "code 200 string",
			resp: map[string]any{"code": "200"},
			want: true,
		},
		{
			name: "code 500",
			resp: map[string]any{"success": true, "code": float64(500)},
			want: false,
		},
		{
			name: "code negative",
			resp: map[string]any{"success": true, "code": float64(-1)},
			want: false,
		},
		{
			name: "code failure string",
			resp: map[string]any{"code": "500"},
			want: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := apinextResponseOK(tt.resp); got != tt.want {
				t.Fatalf("apinextResponseOK(%v) = %v, want %v", tt.resp, got, tt.want)
			}
		})
	}
}
