package term

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
)

var (
	mu      sync.Mutex
	active  bool
	pending []string
	endsNL            = true
	stdin   io.Reader = os.Stdin
	stdout  io.Writer = os.Stdout
)

func NonInteractive() bool {
	env := strings.ToLower(strings.TrimSpace(os.Getenv("ENVIRONMENT")))
	if env == "docker" || env == "container" {
		return true
	}
	fi, err := os.Stdin.Stat()
	if err != nil {
		return true
	}
	return fi.Mode()&os.ModeCharDevice == 0
}

func Active() bool {
	mu.Lock()
	defer mu.Unlock()
	return active
}

// WriteConsole 在提示期间把日志先存起来，行中则先补换行。
func WriteConsole(text string) {
	mu.Lock()
	defer mu.Unlock()
	if active {
		pending = append(pending, text)
		return
	}
	at := consoleAtLineStart()
	if (at != nil && !*at) || (at == nil && !endsNL) {
		text = "\n" + text
	}
	fmt.Fprint(stdout, text)
	syncOut()
	endsNL = strings.HasSuffix(text, "\n")
}

func Ask(prompt string) (string, error) {
	mu.Lock()
	active = true
	if prompt != "" {
		endsNL = false
	}
	mu.Unlock()

	if prompt != "" {
		fmt.Fprint(stdout, prompt)
		syncOut()
	}
	reader := bufio.NewReader(stdin)
	line, err := reader.ReadString('\n')
	empty := line == "" && err != nil

	mu.Lock()
	active = false
	tty := isTTY()
	if !tty {
		if prompt != "" {
			fmt.Fprint(stdout, "\n")
		}
		endsNL = true
	} else if prompt != "" {
		endsNL = true
	}
	for _, text := range pending {
		at := consoleAtLineStart()
		if (at != nil && !*at) || (at == nil && !endsNL) {
			text = "\n" + text
		}
		fmt.Fprint(stdout, text)
		endsNL = strings.HasSuffix(text, "\n")
	}
	pending = nil
	syncOut()
	mu.Unlock()

	if empty {
		return "", io.EOF
	}
	return strings.TrimRight(line, "\r\n"), nil
}

func isTTY() bool {
	fi, err := os.Stdin.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice != 0
}

func syncOut() {
	if s, ok := stdout.(interface{ Sync() error }); ok {
		_ = s.Sync()
	}
}
