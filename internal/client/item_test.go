package client

import (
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
