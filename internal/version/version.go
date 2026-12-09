package version

import (
	"regexp"
	"strings"
)

var BuildVersion string

const Current = "4.0.1"

func Number() string {
	if BuildVersion != "" {
		return BuildVersion
	}
	return Current
}

func String() string {
	return "v" + Number()
}

func Parse(text string) []int {
	parts := regexp.MustCompile(`\d+`).FindAllString(text, -1)
	out := make([]int, 0, len(parts))
	for _, p := range parts {
		n := 0
		for _, c := range p {
			n = n*10 + int(c-'0')
		}
		out = append(out, n)
	}
	return out
}

func Less(a, b string) bool {
	av, bv := Parse(a), Parse(b)
	n := len(av)
	if len(bv) > n {
		n = len(bv)
	}
	for i := 0; i < n; i++ {
		ai, bi := 0, 0
		if i < len(av) {
			ai = av[i]
		}
		if i < len(bv) {
			bi = bv[i]
		}
		if ai != bi {
			return ai < bi
		}
	}
	return false
}

func Trim(s string) string { return strings.TrimSpace(s) }
