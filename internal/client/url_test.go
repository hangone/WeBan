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
