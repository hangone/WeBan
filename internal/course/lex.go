package course

import (
	"strings"
	"unicode"

	"github.com/dlclark/regexp2"
)

// 模板字符串的反引号不能写进原生字符串。
var jsTokenRE = mustCompile(
	`\s+|//[^\n]*|/\*[\s\S]*?\*/|"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'|`+"`(?:\\\\.|[^`\\\\])*`"+`|[\w$]+|=>|\+\+|--|.`,
	regexp2.Singleline,
)

var jsRegexLitRE = mustCompile(`/(?:\\.|\[(?:\\.|[^\]\\])*\]|[^/\\\n])+/[a-z]*`, regexp2.None)

type jsTok struct {
	pos     int
	value   string
	comment bool
}

func jsTokens(script []rune) []jsTok {
	prefixes := map[string]struct{}{
		"return": {}, "throw": {}, "case": {}, "typeof": {}, "void": {}, "delete": {},
		"yield": {}, "await": {}, "in": {}, "of": {}, "new": {},
	}
	allow := map[string]struct{}{
		"(": {}, "[": {}, "{": {}, "=": {}, ",": {}, ":": {}, ";": {}, "!": {}, "?": {},
		"&": {}, "|": {}, "+": {}, "-": {}, "*": {}, "%": {}, "~": {}, "^": {}, "<": {},
		">": {}, "=>": {},
	}
	var out []jsTok
	pos := 0
	allowRegex := true
	for pos < len(script) {
		var tok *regexp2.Match
		isRegex := false
		if allowRegex && script[pos] == '/' && !hasPrefixAt(script, pos, "//") && !hasPrefixAt(script, pos, "/*") {
			tok = matchAt(jsRegexLitRE, script, pos)
			isRegex = tok != nil
		}
		if tok == nil {
			tok = matchAt(jsTokenRE, script, pos)
		}
		if tok == nil {
			break
		}
		value := tok.String()
		comment := !isRegex && (strings.HasPrefix(value, "//") || strings.HasPrefix(value, "/*"))
		out = append(out, jsTok{pos: tok.Index, value: value, comment: comment})
		pos = tok.Index + tok.Length
		if isWhitespace(value) || comment {
			continue
		}
		_, inPre := prefixes[value]
		_, inAllow := allow[value]
		allowRegex = !isRegex && (inPre || inAllow)
	}
	return out
}

func hasPrefixAt(s []rune, pos int, prefix string) bool {
	p := []rune(prefix)
	if pos+len(p) > len(s) {
		return false
	}
	for i, r := range p {
		if s[pos+i] != r {
			return false
		}
	}
	return true
}

func isWhitespace(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !unicode.IsSpace(r) {
			return false
		}
	}
	return true
}

func StripJSComments(content string) string {
	var b strings.Builder
	for _, tok := range jsTokens([]rune(content)) {
		if tok.comment {
			b.WriteByte(' ')
		} else {
			b.WriteString(tok.value)
		}
	}
	return b.String()
}

func jsBlockEnd(script []rune, start int) int {
	depth := 1
	for _, tok := range jsTokens(from(script, start)) {
		if tok.comment {
			continue
		}
		if tok.value == "{" {
			depth++
		} else if tok.value == "}" {
			depth--
		}
		if depth == 0 {
			return start + tok.pos
		}
	}
	return len(script)
}
