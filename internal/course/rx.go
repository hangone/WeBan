package course

import (
	"strings"

	"github.com/dlclark/regexp2"
)

func mustCompile(pattern string, opt regexp2.RegexOptions) *regexp2.Regexp {
	re, err := regexp2.Compile(pattern, opt)
	if err != nil {
		panic("regexp2 " + pattern + ": " + err.Error())
	}
	return re
}

func search(re *regexp2.Regexp, text []rune) *regexp2.Match {
	if len(text) == 0 && re == nil {
		return nil
	}
	m, err := re.FindRunesMatch(text)
	if err != nil {
		panic(err)
	}
	return m
}

func matchAt(re *regexp2.Regexp, text []rune, pos int) *regexp2.Match {
	if pos < 0 || pos > len(text) {
		return nil
	}
	m, err := re.FindRunesMatchStartingAt(text, pos)
	if err != nil {
		panic(err)
	}
	if m == nil || m.Index != pos {
		return nil
	}
	return m
}

func findAll(re *regexp2.Regexp, text []rune) []*regexp2.Match {
	var out []*regexp2.Match
	m, err := re.FindRunesMatch(text)
	if err != nil {
		panic(err)
	}
	for m != nil {
		out = append(out, m)
		m, err = re.FindNextMatch(m)
		if err != nil {
			panic(err)
		}
	}
	return out
}

func fullMatch(re *regexp2.Regexp, text []rune) *regexp2.Match {
	m := search(re, text)
	if m == nil || m.Index != 0 || m.Length != len(text) {
		return nil
	}
	return m
}

func replaceAll(re *regexp2.Regexp, text []rune, repl func(*regexp2.Match) string) []rune {
	var b strings.Builder
	pos := 0
	for _, m := range findAll(re, text) {
		if m.Index < pos {
			continue
		}
		b.WriteString(string(text[pos:m.Index]))
		b.WriteString(repl(m))
		pos = m.Index + m.Length
		if m.Length == 0 {
			pos++
		}
	}
	if pos < len(text) {
		b.WriteString(string(text[pos:]))
	}
	return []rune(b.String())
}

func group(m *regexp2.Match, n int) (string, bool) {
	if m == nil {
		return "", false
	}
	gr := m.GroupByNumber(n)
	if gr == nil || len(gr.Captures) == 0 {
		return "", false
	}
	return gr.String(), true
}

func group1(m *regexp2.Match) string {
	s, _ := group(m, 1)
	return s
}

func from(s []rune, i int) []rune {
	if i < 0 {
		i = 0
	}
	if i > len(s) {
		return nil
	}
	return s[i:]
}

func sub(s []rune, i, j int) []rune {
	if i < 0 {
		i = 0
	}
	if i > len(s) {
		i = len(s)
	}
	if j > len(s) {
		j = len(s)
	}
	if j < i {
		j = i
	}
	return s[i:j]
}

func splice(s []rune, i, j int, insert []rune) []rune {
	if i < 0 {
		i = 0
	}
	if i > len(s) {
		i = len(s)
	}
	if j < i {
		j = i
	}
	if j > len(s) {
		j = len(s)
	}
	out := make([]rune, 0, i+len(insert)+len(s)-j)
	out = append(out, s[:i]...)
	out = append(out, insert...)
	out = append(out, s[j:]...)
	return out
}

func containsStr(ss []string, s string) bool {
	for _, v := range ss {
		if v == s {
			return true
		}
	}
	return false
}

func indexOf(ss []string, s string) int {
	for i, v := range ss {
		if v == s {
			return i
		}
	}
	return -1
}

func uniqueStr(ss []string) []string {
	seen := make(map[string]struct{}, len(ss))
	out := make([]string, 0, len(ss))
	for _, s := range ss {
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	return out
}
