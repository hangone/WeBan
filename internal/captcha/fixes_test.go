package captcha

import (
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestTailBufConcurrent(t *testing.T) {
	var buf tailBuf
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				buf.add("line")
				_ = buf.tail()
			}
		}()
	}
	wg.Wait()
	if got := buf.tail(); got == "" {
		t.Fatal("tail is empty")
	}
}

func TestWindowsBrowserCandidatesIncludeGoogle(t *testing.T) {
	candidates := windowsBrowserCandidates(`C:\Users\a\AppData\Local`, `C:\Program Files`, `C:\Program Files`, `C:\Program Files (x86)`)
	want := filepath.Join(`C:\Users\a\AppData\Local`, filepath.FromSlash("Google/Chrome"), "Application", "chrome.exe")
	found := false
	for _, candidate := range candidates {
		if candidate == want {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("candidates missing %q: %q", want, candidates)
	}
	for _, candidate := range candidates {
		if strings.HasSuffix(candidate, filepath.Join("AppData", "Local", "Chrome", "Application", "chrome.exe")) {
			t.Fatalf("unexpected non-Google Chrome path: %q", candidate)
		}
	}
}
