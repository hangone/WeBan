//go:build windows

package captcha

import (
	"os"
	"os/exec"

	"golang.org/x/sys/windows/registry"
)

func setProcAttr(cmd *exec.Cmd) {}

func signalStop(p *os.Process) { _ = p.Kill() }

func signalKill(p *os.Process) { _ = p.Kill() }

func isRoot() bool { return false }

func registryCandidates() []string {
	keys := []struct {
		hive registry.Key
		path string
	}{
		{registry.CURRENT_USER, `SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\chrome.exe`},
		{registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\chrome.exe`},
		{registry.CURRENT_USER, `SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\msedge.exe`},
		{registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\msedge.exe`},
	}
	var out []string
	for _, k := range keys {
		key, err := registry.OpenKey(k.hive, k.path, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		val, _, err := key.GetStringValue("")
		key.Close()
		if err != nil || val == "" || !isFile(val) {
			continue
		}
		out = append(out, val)
	}
	return out
}
