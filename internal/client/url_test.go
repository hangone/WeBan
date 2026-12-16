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
