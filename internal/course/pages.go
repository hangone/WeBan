package course

import (
	"errors"
	"strconv"
	"strings"

	"github.com/dlclark/regexp2"
)

var (
	errExpand = errors.New("无法解析动态内容页，跳过本门课程，请在官网完成该课程")
	errTrace  = errors.New("题目返回正文后的轨迹路径无法完整解析，跳过本门课程")

	nonstrMapRE = mustCompile(`(?:const|var|let)\s+nonstrMap\s*=\s*new\s+Map\(\[([\s\S]*?)\]\)`, regexp2.None)
	pageIDMapRE = mustCompile(`(?:const|var|let)\s+pageIdMap\s*=\s*new\s+Map\(\[([\s\S]*?)\]\)`, regexp2.None)
	anyMapRE    = mustCompile(`new\s+Map\(\[([\s\S]*?)\]\)`, regexp2.None)
	mapEntryRE  = mustCompile(`\[(\d+),\s*['"]([^'"]+)['"]\]`, regexp2.None)

	navSectionRE    = mustCompile(`<section\b[^>]*class="([^"]*\bpage-item\b[^"]*)"`, regexp2.None)
	questionPageRE  = mustCompile(`<section\b[^>]*class="([^"]*\bpage-item\b[^"]*)"[^>]*>(?:(?!</section>).)*?(?:data-all-answer|page-commit)`, regexp2.Singleline)
	pageNumSearchRE = mustCompile(`page-(\d+)`, regexp2.None)
	pageNameRE      = mustCompile(`page-(?:\d+|aq\d+|at\d+|af\d+)`, regexp2.None)
	pageNumRE       = mustCompile(`page-\d+`, regexp2.None)

	classAttrRE   = mustCompile(`class=["']([^"']+)["']`, regexp2.None)
	pageItemRE    = mustCompile(`<section\b[^>]*class=["']([^"']+)["'][^>]*>([\s\S]*?)(?=<section\b[^>]*class=["'][^"']*\bpage-item\b|$)`, regexp2.None)
	scriptTagRE   = mustCompile(`<script\b[^>]*>[\s\S]*?</script>`, regexp2.IgnoreCase)
	templateRE    = mustCompile(`([\w$]+)\s*\+=\s*`+"`([^`]+)`", regexp2.None)
	dynPageRE     = mustCompile(`<section\b[^>]*\bpage-item\b[^>]*\bpage-\$\{`, regexp2.None)
	forLoopRE     = mustCompile(`\bfor\s*\(([^)]*)\)\s*\{`, regexp2.None)
	forHeaderRE   = mustCompile(`\s*(?:let|var)\s+([\w$]+)\s*=\s*(\d+)\s*;\s*\1\s*(<=?)\s*(\d+)\s*;\s*\1\s*\+\+\s*`, regexp2.None)
	fnDeclRE      = mustCompile(`\bfunction\s+([\w$]+)\s*\(\s*\)\s*\{`, regexp2.None)
	sectionOpenRE = mustCompile(`<section\b[^>]*class=["']([^"']+)["'][^>]*>`, regexp2.None)
	sectionTagRE  = mustCompile(`<(/?)section\b[^>]*>`, regexp2.None)
)

func ExtractMap(content string) map[int]string {
	text := []rune(content)
	for _, re := range []*regexp2.Regexp{nonstrMapRE, pageIDMapRE} {
		m := search(re, text)
		if m == nil {
			continue
		}
		inner, ok := group(m, 1)
		if !ok {
			continue
		}
		if mp := mapEntries([]rune(inner)); len(mp) > 0 {
			return mp
		}
	}
	for _, m := range findAll(anyMapRE, text) {
		inner, ok := group(m, 1)
		if !ok {
			continue
		}
		if mp := mapEntries([]rune(inner)); len(mp) > 0 {
			return mp
		}
	}
	return map[int]string{}
}

func mapEntries(s []rune) map[int]string {
	ms := findAll(mapEntryRE, s)
	if len(ms) == 0 {
		return nil
	}
	out := make(map[int]string, len(ms))
	for _, m := range ms {
		k, ok1 := group(m, 1)
		v, ok2 := group(m, 2)
		if !ok1 || !ok2 {
			continue
		}
		n, err := strconv.Atoi(k)
		if err != nil {
			continue
		}
		out[n] = v
	}
	return out
}

func CheckExam(content string) bool {
	return strings.Contains(content, "saveExamQuestion") || strings.Contains(content, "listQuestions")
}

func CountNavPages(html string) (navPages, questionPages int) {
	text := []rune(html)
	contentPages := 0
	hasStart := false
	for _, m := range findAll(navSectionRE, text) {
		cls := group1(m)
		classes := strings.Fields(cls)
		if containsStr(classes, "btn-next-prev") {
			continue
		}
		if containsStr(classes, "page-end") || containsStr(classes, "page-success") || containsStr(classes, "page-fail") {
			continue
		}
		if containsStr(classes, "page-start") {
			hasStart = true
			continue
		}
		if search(pageNumSearchRE, []rune(cls)) != nil {
			contentPages++
		}
	}
	for _, m := range findAll(questionPageRE, text) {
		if search(pageNumSearchRE, []rune(group1(m))) != nil {
			questionPages++
		}
	}
	navPages = contentPages
	if hasStart {
		navPages++
	}
	return navPages, questionPages
}

type pageSection struct {
	classes string
	body    []rune
}

func pageSections(html []rune) []pageSection {
	ms := findAll(pageItemRE, html)
	out := make([]pageSection, 0, len(ms))
	for _, m := range ms {
		body, _ := group(m, 2)
		out = append(out, pageSection{classes: group1(m), body: []rune(body)})
	}
	return out
}

func pageNames(sections []pageSection) []string {
	names := make([]string, len(sections))
	for i, sec := range sections {
		names[i] = ""
		for _, name := range strings.Fields(sec.classes) {
			if fullMatch(pageNameRE, []rune(name)) != nil {
				names[i] = name
				break
			}
		}
	}
	return names
}

func classLists(fragment []rune) [][]string {
	ms := findAll(classAttrRE, fragment)
	out := make([][]string, len(ms))
	for i, m := range ms {
		out[i] = strings.Fields(group1(m))
	}
	return out
}

func hasClass(fragment []rune, name string) bool {
	for _, classes := range classLists(fragment) {
		if containsStr(classes, name) {
			return true
		}
	}
	return false
}

func intersects(set map[string]struct{}, classes []string) bool {
	for _, c := range classes {
		if _, ok := set[c]; ok {
			return true
		}
	}
	return false
}

func anyClassSet(fragment []rune, set map[string]struct{}) bool {
	for _, classes := range classLists(fragment) {
		if intersects(set, classes) {
			return true
		}
	}
	return false
}

func countClassSet(fragment []rune, set map[string]struct{}) int {
	n := 0
	for _, classes := range classLists(fragment) {
		if intersects(set, classes) {
			n++
		}
	}
	return n
}

func ExpandCoursePages(html, script string) (string, error) {
	h := replaceAll(scriptTagRE, []rune(html), func(*regexp2.Match) string { return "" })
	s := []rune(script)
	for _, template := range findAll(templateRE, s) {
		fragment, _ := group(template, 2)
		if search(dynPageRE, []rune(fragment)) == nil {
			continue
		}
		var loops []*regexp2.Match
		for _, m := range findAll(forLoopRE, s) {
			end := m.Index + m.Length
			if end <= template.Index && template.Index < jsBlockEnd(s, end) {
				loops = append(loops, m)
			}
		}
		if len(loops) != 1 {
			return "", errExpand
		}
		loop := loops[0]
		loopEnd := jsBlockEnd(s, loop.Index+loop.Length)
		header := fullMatch(forHeaderRE, []rune(group1(loop)))
		body := strings.TrimSpace(strings.TrimRight(strings.TrimSpace(string(sub(s, loop.Index+loop.Length, loopEnd))), ";"))
		if header == nil || body != template.String() {
			return "", errExpand
		}
		variable, _ := group(header, 1)
		first, _ := group(header, 2)
		op, _ := group(header, 3)
		last, _ := group(header, 4)
		begin, err1 := strconv.Atoi(first)
		endN, err2 := strconv.Atoi(last)
		if err1 != nil || err2 != nil {
			return "", errExpand
		}
		stop := endN
		if op == "<=" {
			stop++
		}
		if diff := stop - begin; diff <= 0 || diff > 1000 {
			return "", errExpand
		}
		var fns []*regexp2.Match
		for _, m := range findAll(fnDeclRE, s) {
			if m.Index+m.Length <= loop.Index && loop.Index < jsBlockEnd(s, m.Index+m.Length) {
				fns = append(fns, m)
			}
		}
		if len(fns) != 1 {
			return "", errExpand
		}
		fn := fns[0]
		fnEnd := jsBlockEnd(s, fn.Index+fn.Length)
		declRE := mustCompile(`\b(?:var|let|const)\s+`+regexp2.Escape(group1(template))+`\s*=\s*(?:''|"")\s*;\s*$`, regexp2.None)
		if search(declRE, sub(s, 0, fn.Index)) == nil {
			return "", errExpand
		}
		callRE := mustCompile(`\s*;?\s*`+regexp2.Escape(group1(fn))+`\s*\(\s*\)\s*;`, regexp2.None)
		if strings.TrimSpace(string(sub(s, fn.Index+fn.Length, loop.Index))) != "" || matchAt(callRE, from(s, fnEnd+1), 0) == nil {
			return "", errExpand
		}
		insRE := mustCompile(`\s*\$\(["']\.([\w-]+)["']\)\.after\(\s*`+regexp2.Escape(group1(template))+`\s*\)\s*;?\s*`, regexp2.None)
		insertion := fullMatch(insRE, sub(s, loopEnd+1, fnEnd))
		if insertion == nil {
			return "", errExpand
		}
		expr := mustCompile(`\$\{\s*`+regexp2.Escape(variable)+`\s*\}`, regexp2.None)
		zeroed := string(replaceAll(expr, []rune(fragment), func(*regexp2.Match) string { return "0" }))
		if strings.Contains(zeroed, "${") {
			return "", errExpand
		}
		anchorName := group1(insertion)
		var anchors []*regexp2.Match
		for _, m := range findAll(sectionOpenRE, h) {
			if containsStr(strings.Fields(group1(m)), anchorName) {
				anchors = append(anchors, m)
			}
		}
		if len(anchors) != 1 {
			return "", errExpand
		}
		depth := 1
		pos := -1
		base := anchors[0].Index + anchors[0].Length
		for _, tag := range findAll(sectionTagRE, from(h, base)) {
			if group1(tag) == "/" {
				depth--
			} else {
				depth++
			}
			if depth == 0 {
				pos = base + tag.Index + tag.Length
				break
			}
		}
		if pos < 0 {
			return "", errExpand
		}
		var pages []rune
		frag := []rune(fragment)
		for index := begin; index < stop; index++ {
			n := strconv.Itoa(index)
			pages = append(pages, replaceAll(expr, frag, func(*regexp2.Match) string { return n })...)
		}
		h = splice(h, pos, pos, pages)
	}
	return string(h), nil
}
