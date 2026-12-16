package client

import (
	"strings"
	"testing"
)

func TestFormatDuration(t *testing.T) {
	if got := formatDuration(3661); got != "1h01m01s" {
		t.Fatalf("3661 -> %s", got)
	}
	if got := formatDuration(61); got != "1m01s" {
		t.Fatalf("61 -> %s", got)
	}
	if got := formatDuration(5); got != "5s" {
		t.Fatalf("5 -> %s", got)
	}
}

func TestCodeIs0(t *testing.T) {
	if !codeIs0(map[string]any{"code": "0"}) {
		t.Fatal("string 0")
	}
	if codeIs0(map[string]any{"code": float64(0)}) {
		t.Fatal("number 0")
	}
	if codeIs0(map[string]any{}) {
		t.Fatal("missing")
	}
}

func TestMergeCourseQuery(t *testing.T) {
	got, err := mergeCourseQuery(
		"https://mcwk.mycourse.cn/course/A/A.html?userId=keep&lyra=lyra",
		map[string]any{"userProjectId": "p1", "projectType": "special"},
		map[string]any{"resourceId": "c1", "praiseNum": "3"},
		map[string]any{"userId": "u1", "userName": "a b"},
	)
	if err != nil {
		t.Fatal(err)
	}
	want := "https://mcwk.mycourse.cn/course/A/A.html?userId=keep&lyra=lyra&userProjectId=p1&courseId=c1&userName=a+b&projectType=special&projectId=undefined&protocol=true&link=3&certificateId=undefined&userActivityState=undefined&step=undefined&index=undefined&viewStep=undefined"
	if got != want {
		t.Fatalf("\n%s\n%s", got, want)
	}
	if strings.Contains(got, "weiban=") {
		t.Fatal(got)
	}
	got, err = mergeCourseQuery(
		"https://mcwk.mycourse.cn/course/A/A.html?userProjectId=old",
		map[string]any{"userProjectId": "new", "projectCategory": float64(3)},
		map[string]any{"resourceId": "c1"},
		map[string]any{"userId": "u1", "realName": "n"},
	)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "userProjectId=old") || strings.Contains(got, "userProjectId=new") {
		t.Fatal(got)
	}
	if !strings.Contains(got, "weiban=weiban") || !strings.Contains(got, "userName=n") || !strings.Contains(got, "projectType=special") {
		t.Fatal(got)
	}
}

func TestIsMcwkCourseURL(t *testing.T) {
	cases := []struct {
		raw  string
		want bool
	}{
		{"https://mcwk.mycourse.cn/course/A16014/A16014.html", true},
		{"https://mcwk.mycourse.cn/course/A16014/A16014.html?userId=u1", true},
		{"https://mp.weixin.qq.com/s/vEOZT-jh-vgmoZzpXITNQQ", false},
		{"https://mcwk.mycourse.cn/js/sdk.js", false},
		{"https://open.mycourse.cn/proteus/usercourse/finish.do", false},
		{"://bad-url", false},
	}
	for _, test := range cases {
		if got := isMcwkCourseURL(test.raw); got != test.want {
			t.Errorf("isMcwkCourseURL(%q)=%v want %v", test.raw, got, test.want)
		}
	}
}

func TestMergeCourseQuerySource2Mcwk(t *testing.T) {
	raw := "https://mcwk.mycourse.cn/course/A16014/A16014.html?userCourseId=uc1&tenantCode=73000001"
	if !isMcwkCourseURL(raw) {
		t.Fatal("source=2 课程页应识别为 mcwk 课程页")
	}
	got, err := mergeCourseQuery(
		raw,
		map[string]any{"userProjectId": "p1", "projectType": "special"},
		map[string]any{"resourceId": "c1", "praiseNum": "3"},
		map[string]any{"userId": "u1", "userName": "name"},
	)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"userCourseId=uc1", "tenantCode=73000001", "weiban=weiban", "userProjectId=p1"} {
		if !strings.Contains(got, want) {
			t.Fatalf("%s missing %s", got, want)
		}
	}
}

func TestCourseCodeFrom(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want string
	}{
		{
			name: "wkzy lowercase hex",
			raw:  "https://wkzy.mycourse.cn/9080/04a4785d83b59babd3a117df35195c80/A15013.html",
			want: "A15013",
		},
		{
			name: "wkzy uppercase hex",
			raw:  "https://wkzy.mycourse.cn/9080/04A4785D83B59BABD3A117DF35195C80/A15013.html",
			want: "A15013",
		},
		{
			name: "wkzy video",
			raw:  "https://wkzy.mycourse.cn/video/videoPlayer.html?videoURL=A15002.mp4",
			want: "A15002",
		},
		{
			name: "mcwk index",
			raw:  "https://mcwk.mycourse.cn/course/A03012/index.html",
			want: "A03012",
		},
		{
			name: "mcwk nested index",
			raw:  "https://mcwk.mycourse.cn/course/life/life052/index.html",
			want: "life052",
		},
		{
			name: "mcwk trailing slash",
			raw:  "https://mcwk.mycourse.cn/course/life/life052/",
			want: "life052",
		},
		{
			name: "mcwk html",
			raw:  "https://mcwk.mycourse.cn/course/A/A.html",
			want: "A",
		},
		{
			name: "mcwk query and fragment",
			raw:  "https://mcwk.mycourse.cn/course/A03012/index.html?userId=u1#section",
			want: "A03012",
		},
		{
			name: "unrecognized path",
			raw:  "https://mcwk.mycourse.cn/js/sdk.js",
			want: "",
		},
		{
			name: "malformed url",
			raw:  "://bad-url",
			want: "",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := courseCodeFrom(tt.raw); got != tt.want {
				t.Fatalf("courseCodeFrom(%q) = %q, want %q", tt.raw, got, tt.want)
			}
		})
	}
}

func TestCourseURLKind(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want string
	}{
		{
			name: "mcwk page",
			raw:  "https://mcwk.mycourse.cn/course/A16014/A16014.html?userId=u1",
			want: courseKindMcwk,
		},
		{
			name: "mcwk trailing slash",
			raw:  "https://mcwk.mycourse.cn/course/life/life052/",
			want: courseKindMcwk,
		},
		{
			name: "wkzy page",
			raw:  "https://wkzy.mycourse.cn/9080/04a4785d83b59babd3a117df35195c80/A15013.html",
			want: courseKindWkzy,
		},
		{
			name: "wkzy uppercase hex",
			raw:  "https://wkzy.mycourse.cn/9080/04A4785D83B59BABD3A117DF35195C80/A15013.html",
			want: courseKindWkzy,
		},
		{
			name: "video page",
			raw:  "https://wkzy.mycourse.cn/video/videoPlayer.html?videoURL=A15002.mp4",
			want: courseKindVideo,
		},
		{
			name: "external domain",
			raw:  "https://mp.weixin.qq.com/s/abc",
			want: courseKindExternal,
		},
		{
			name: "external course path",
			raw:  "https://example.com/course/A/A.html",
			want: courseKindExternal,
		},
		{
			name: "unknown mycourse script",
			raw:  "https://mcwk.mycourse.cn/js/sdk.js",
			want: courseKindUnknown,
		},
		{
			name: "unknown mycourse api",
			raw:  "https://open.mycourse.cn/proteus/usercourse/finish.do",
			want: courseKindUnknown,
		},
		{
			name: "malformed without scheme",
			raw:  "://bad-url",
			want: courseKindUnknown,
		},
		{
			name: "malformed escape",
			raw:  "https://mcwk.mycourse.cn/course/%zz",
			want: courseKindUnknown,
		},
		{
			name: "empty",
			raw:  "",
			want: courseKindUnknown,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := courseURLKind(tt.raw); got != tt.want {
				t.Fatalf("courseURLKind(%q) = %q, want %q", tt.raw, got, tt.want)
			}
		})
	}
}

func TestCourseHTMLURL(t *testing.T) {
	tests := []struct {
		name       string
		courseCode string
		courseURL  string
		want       string
	}{
		{
			name:       "wkzy keeps query and strips fragment",
			courseCode: "A15013",
			courseURL:  "https://wkzy.mycourse.cn/9080/04a4785d83b59babd3a117df35195c80/A15013.html?userid=u1&jiaoxuejihuaid=j1#section",
			want:       "https://wkzy.mycourse.cn/9080/04a4785d83b59babd3a117df35195c80/A15013.html?userid=u1&jiaoxuejihuaid=j1",
		},
		{
			name:       "video keeps query and strips fragment",
			courseCode: "A15002",
			courseURL:  "https://wkzy.mycourse.cn/video/videoPlayer.html?videoURL=A15002.mp4#player",
			want:       "https://wkzy.mycourse.cn/video/videoPlayer.html?videoURL=A15002.mp4",
		},
		{
			name:       "mcwk keeps query and strips fragment",
			courseCode: "A",
			courseURL:  "https://mcwk.mycourse.cn/course/A/A.html?userId=keep&weiban=weiban#top",
			want:       "https://mcwk.mycourse.cn/course/A/A.html?userId=keep&weiban=weiban",
		},
		{
			name:       "fallback without url",
			courseCode: "A15013",
			courseURL:  "",
			want:       "https://mcwk.mycourse.cn/course/A15013/A15013.html",
		},
		{
			name:       "fallback without course code",
			courseCode: "A15013",
			courseURL:  "https://mcwk.mycourse.cn/js/sdk.js",
			want:       "https://mcwk.mycourse.cn/course/A15013/A15013.html",
		},
		{
			name:       "fallback external url",
			courseCode: "life052",
			courseURL:  "https://example.com/foo",
			want:       "https://mcwk.mycourse.cn/course/life052/life052.html",
		},
		{
			name:       "fragment removed before code detection",
			courseCode: "A15013",
			courseURL:  "https://mcwk.mycourse.cn/js/sdk.js#/course/A15013/A15013.html",
			want:       "https://mcwk.mycourse.cn/course/A15013/A15013.html",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := courseHTMLURL(tt.courseCode, tt.courseURL); got != tt.want {
				t.Fatalf("courseHTMLURL(%q, %q) = %q, want %q", tt.courseCode, tt.courseURL, got, tt.want)
			}
		})
	}
}
