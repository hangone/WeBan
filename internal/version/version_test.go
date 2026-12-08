package version

import "testing"

func TestBuildVersionString(t *testing.T) {
	oldVersion := BuildVersion
	t.Cleanup(func() { BuildVersion = oldVersion })
	BuildVersion = "9.8.7-release"
	if got := String(); got != "v9.8.7-release" {
		t.Fatalf("build version = %q", got)
	}
}
