package logx

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/hangone/WeBan/internal/term"
)

type Logger struct {
	account string
}

type sink struct {
	file    *os.File
	account string
	console bool
}

var (
	mu    sync.Mutex
	sinks []*sink
)

func System() *Logger { return &Logger{account: "系统"} }

func (l *Logger) With(account string) *Logger {
	if account == "" {
		account = "系统"
	}
	return &Logger{account: account}
}

func (l *Logger) Debug(msg string)   { write(l.account, "DEBUG", msg) }
func (l *Logger) Info(msg string)    { write(l.account, "INFO", msg) }
func (l *Logger) Success(msg string) { write(l.account, "SUCCESS", msg) }
func (l *Logger) Warning(msg string) { write(l.account, "WARNING", msg) }
func (l *Logger) Error(msg string)   { write(l.account, "ERROR", msg) }

func (l *Logger) Debugf(f string, a ...any)   { l.Debug(fmt.Sprintf(f, a...)) }
func (l *Logger) Infof(f string, a ...any)    { l.Info(fmt.Sprintf(f, a...)) }
func (l *Logger) Successf(f string, a ...any) { l.Success(fmt.Sprintf(f, a...)) }
func (l *Logger) Warningf(f string, a ...any) { l.Warning(fmt.Sprintf(f, a...)) }
func (l *Logger) Errorf(f string, a ...any)   { l.Error(fmt.Sprintf(f, a...)) }

func Init(logsDir, runTS string) error {
	if err := os.MkdirAll(logsDir, 0o755); err != nil {
		return err
	}
	cleanOld(logsDir)
	mu.Lock()
	for _, s := range sinks {
		if s.file != nil {
			s.file.Close()
		}
	}
	sinks = []*sink{{console: true}}
	mu.Unlock()
	f, err := os.OpenFile(filepath.Join(logsDir, "weban-"+runTS+".log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	mu.Lock()
	sinks = append(sinks, &sink{file: f})
	mu.Unlock()
	return nil
}

func AddAccountFile(account, path string) (remove func(), err error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, err
	}
	s := &sink{file: f, account: account}
	mu.Lock()
	sinks = append(sinks, s)
	mu.Unlock()
	return func() {
		mu.Lock()
		defer mu.Unlock()
		next := sinks[:0]
		for _, cur := range sinks {
			if cur == s {
				cur.file.Close()
				continue
			}
			next = append(next, cur)
		}
		sinks = next
	}, nil
}

func write(account, level, msg string) {
	if account == "" {
		account = "系统"
	}
	line := fmt.Sprintf("%s|%-7s|%s|%s\n", time.Now().Format("2006-01-02 15:04:05"), level, account, msg)
	mu.Lock()
	list := make([]*sink, len(sinks))
	copy(list, sinks)
	mu.Unlock()
	for _, s := range list {
		if s.account != "" && s.account != account {
			continue
		}
		if s.console {
			text := msg
			if level == "DEBUG" {
				text = strings.ReplaceAll(strings.ReplaceAll(msg, "\n", `\n`), "\r", `\r`)
				if len(text) > 2000 {
					text = text[:2000]
				}
			}
			term.WriteConsole(colorLine(time.Now(), level, account, text))
			continue
		}
		if s.file != nil {
			_, _ = s.file.WriteString(line)
		}
	}
}

func colorLine(now time.Time, level, account, msg string) string {
	ts := now.Format("2006-01-02 15:04:05")
	lv := fmt.Sprintf("%-7s", level)
	plain := ts + "|" + lv + "|" + account + "|" + msg + "\n"
	if !isTTY() {
		return plain
	}
	lc := "32"
	switch level {
	case "DEBUG":
		lc = "36"
	case "WARNING":
		lc = "33"
	case "ERROR":
		lc = "31"
	}
	return "\x1b[32m" + ts + "\x1b[0m|\x1b[" + lc + "m" + lv + "\x1b[0m|\x1b[34m" + account + "\x1b[0m|\x1b[36m" + msg + "\x1b[0m\n"
}

func isTTY() bool {
	fi, err := os.Stdout.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice != 0
}

func cleanOld(dir string) {
	cutoff := time.Now().Add(-7 * 24 * time.Hour)
	_ = filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			if entry != nil && entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.IsDir() {
			return nil
		}
		name := entry.Name()
		if !strings.HasPrefix(name, "weban-") || !strings.HasSuffix(name, ".log") {
			return nil
		}
		info, err := entry.Info()
		if err != nil || info.ModTime().After(cutoff) {
			return nil
		}
		_ = os.Remove(path)
		return nil
	})
}
