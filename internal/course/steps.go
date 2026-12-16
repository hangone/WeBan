package course

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/dlclark/regexp2"
)

var (
	traceNextRE   = mustCompile(`callApinext\(["']next["']\s*,\s*2`, regexp2.None)
	tracePrevRE   = mustCompile(`callApinext\(["']prev["']\s*,\s*2`, regexp2.None)
	traceFinishRE = mustCompile(`callApinext\(["']next["']\s*,\s*1`, regexp2.None)
	callAPIRE     = mustCompile(`\bcallApinext\s*\(`, regexp2.None)

	directHandlerRE = mustCompile(`(?:\$\(["']\.([^"']+)["']\)\.(?:on|click)\(\s*(?:["']click["']\s*,\s*)?|document\.querySelector\(["']\.([^"']+)["']\)\.addEventListener\(["']click["']\s*,\s*)function\s*\([^)]*\)\s*\{`, regexp2.None)
	btnNextEachRE   = mustCompile(`\$\(["']\.btn-next["']\)\.each`, regexp2.None)
	startBtnVarRE   = mustCompile(`([\w$]+)=["']\.page-start-btn["']`, regexp2.None)
	anonFnRE        = mustCompile(`function\s*\([^)]*\)\s*\{`, regexp2.None)

	hlsFnRE     = mustCompile(`function\s+Hlsplay\s*\(([^)]*)\)\s*\{`, regexp2.None)
	endedRE     = mustCompile(`(?:\.on|addEventListener)\(["']ended["']`, regexp2.None)
	hlsCallRE   = mustCompile(`\bHlsplay\(\s*["']([^"']+)["']([^()]*)\)`, regexp2.None)
	hlsArgRE    = mustCompile(`["'][^"']*["']|[\w$]+`, regexp2.None)
	targetArgRE = mustCompile(`\$\(\s*([\w$]+)\s*\)\.addClass\(["']page-active`, regexp2.None)
	fixedPageRE = mustCompile(`\$\(["']\.(page-\d+)["']\)\.addClass\(["']page-active`, regexp2.None)
	dotPageRE   = mustCompile(`\.page-\d+`, regexp2.None)

	questionBranchRE = mustCompile(`\bif\s*\([^{};]*\bexamQuestionList\.length\s*>\s*0\s*\)\s*\{`, regexp2.None)
	elseBlockRE      = mustCompile(`\s*else\s*\{`, regexp2.None)
	classMutRE       = mustCompile(`\$\(["']\.(page-[\w-]+)\s+\.([\w-]+)["']\)\.addClass\(["']([\w -]+)["']\)\.removeClass\(["']([\w -]+)["']\)`, regexp2.None)
	offClickRE       = mustCompile(`\$\([^)]*\)\.off\(["']click["']\)`, regexp2.None)
	removeClassRE    = mustCompile(`\$\(["']([^"']+)["']\)\.removeClass\(["']([\w -]+)["']\)`, regexp2.None)
	sectionBlockRE   = mustCompile(`<section\b[^>]*class=["']([^"']+)["'][^>]*>[\s\S]*?</section>`, regexp2.None)

	btnFnRE          = mustCompile(`function\s+BtnFn\s*\(`, regexp2.None)
	activeNextRE     = mustCompile(`\$\(["']\.page-active["']\)\.next\(\)\.addClass\(["']page-active`, regexp2.None)
	afterInsertRE    = mustCompile(`\$\(["']\.(page-\d+)["']\)\.after\(`, regexp2.None)
	reciprocalAddRE  = mustCompile(`\$\(["']\.(page-\d+)["']\)\.addClass\(["']page-reciprocal["']\)`, regexp2.None)
	nextMethodRE     = mustCompile(`key:["']_nextPage["']\s*,\s*value:function\([^)]*\)\s*\{`, regexp2.None)
	getQuestionsRE   = mustCompile(`getQuestions\s*\(`, regexp2.None)
	btnStartRE       = mustCompile(`BtnFn\(["']\.btn-start["']\s*,\s*["']\.page-start["']\s*,\s*["']\.page-((?:aq)?\d+)["']`, regexp2.None)
	btnCeBoxRE       = mustCompile(`(BtnFn\(["']\.btn-ce["']\s*,\s*["']\.)([\w-]+)(["']\s*,\s*["']\.page-aq)`, regexp2.None)
	btnCeEndRE       = mustCompile(`BtnFn\(["']\.btn-ce["']\s*,\s*["']\.page-(\d+)["']\s*,\s*["']\.page-aq`, regexp2.None)
	reciprocalHTMLRE = mustCompile(`<section\b[^>]*class=["'][^"']*\bpage-(\d+)\b[^"']*\bpage-reciprocal\b`, regexp2.None)
	saveExamRE       = mustCompile(`saveExamQuestion\([^;]*?\)\s*\.then\(\s*function\s*\([^)]*\)\s*\{`, regexp2.None)
	terminalRE       = mustCompile(`if\s*\(\s*atsum\s*>=\s*Examnum\s*\)\s*\{`, regexp2.None)
	activePageRE     = mustCompile(`\$\(["']\.(page-\d+)["']\)\.addClass\(["']page-active`, regexp2.None)
	finishFnRE       = mustCompile(`\bfinishWxCourse\s*\(`, regexp2.None)
	btnFnDeclRE      = mustCompile(`function\s+BtnFn\([^)]*\)\s*\{`, regexp2.None)
	btnFnSelRE       = mustCompile(`BtnFn\(["']([^"']+)["']\s*,`, regexp2.None)
	branchRE         = mustCompile(`if\s*\(\s*((?:Btn\s*==+\s*["'][^"']+["']\s*)(?:\|\|\s*Btn\s*==+\s*["'][^"']+["']\s*)*)\)\s*\{`, regexp2.None)
	elseBranchRE     = mustCompile(`\s*else\s*(?:if\s*\(\s*((?:Btn\s*==+\s*["'][^"']+["']\s*)(?:\|\|\s*Btn\s*==+\s*["'][^"']+["']\s*)*)\)\s*)?\s*\{`, regexp2.None)
	buttonTestRE     = mustCompile(`Btn\s*==+\s*["']([^"']+)["']`, regexp2.None)
	bindingRE        = mustCompile(`BtnFn\(["']([^"']+)["']\s*,\s*["']\.([^"']+)["']\s*,\s*["']\.([^"']+)["']`, regexp2.None)
	oneParamFnRE     = mustCompile(`function\s+([\w$]+)\s*\(\s*([\w$]+)\s*\)\s*\{`, regexp2.None)
	parentsBoxRE     = mustCompile(`\.parents\(["']\.box["']\)\.next\(`, regexp2.None)
	navBindRE        = mustCompile(`\$\(["']\.([\w-]+)["']\)\.(?:each|click|on)\(\s*(?:["'][^"']+["']\s*,\s*)?function\s*\([^)]*\)\s*\{`, regexp2.None)
	parentsPageRE    = mustCompile(`\.parents\(["']\.page-item["']\)\.next\(\)\.addClass\(["']page-active`, regexp2.None)
	videoTagRE       = mustCompile(`<video\b[^>]*\bid=["']([^"']+)["']`, regexp2.None)
	scenarioFnRE     = mustCompile(`function\s+([\w$]+)\s*\(([^)]*)\)\s*\{`, regexp2.None)
	jqHandlerRE      = mustCompile(`\$\(["']([^"']+)["']\)\.(?:click|on)\(\s*(?:["'][^"']+["']\s*,\s*)?function\s*\([^)]*\)\s*\{`, regexp2.None)
	activeExactRE    = mustCompile(`\$\(["']\.(page-\d+)["']\)\.addClass\(["']page-active["']\)`, regexp2.None)
	animateRE        = mustCompile(`\$\(["']\.([\w-]+)["']\)\.animate\(\s*\{[^}]*\}\s*,\s*[^,]+,\s*function\s*\([^)]*\)\s*\{`, regexp2.None)
	slFnCallRE       = mustCompile(`\bslFn\(["']`, regexp2.None)
	slFnDeclRE       = mustCompile(`function\s+slFn\([^)]*\)\s*\{`, regexp2.None)
	slCorrectRE      = mustCompile(`if\s*\(\s*arr\.uniq\(\)\.sort\(\)\.toString\(\)\s*==+\s*arrItem\.sort\(\)\.toString\(\)\s*\)\s*\{`, regexp2.None)
	atEachRE         = mustCompile(`\$\(["']\.btn-at(?:01)?["']\)\.each\(function\s*\([^)]*\)\s*\{`, regexp2.None)

	finishCallRE = mustCompile(`\bfinishWxCourse\s*\(\s*\)`, regexp2.None)
	timeoutFnRE  = mustCompile(`\bsetTimeout\(\s*(?:function\s*\([^)]*\)|\([^)]*\)\s*=>)\s*\{`, regexp2.None)
	delayRE      = mustCompile(`\s*,\s*(\d+(?:e\d+)?)\s*\)`, regexp2.None)
	arrowEndRE   = mustCompile(`setTimeout\(\s*\(\s*\)\s*=>\s*$`, regexp2.None)
	btnAtRE      = mustCompile(`(?:\$\(["']\.btn-at["']\)\.(?:on|click)\([^{}]*|\$\(document\)\.on\(["']click["']\s*,\s*["']\.btn-at["']\s*,\s*)function\s*\([^)]*\)\s*\{`, regexp2.None)
)

func DynamicCourseSteps(html, script string, hasQuestions bool, questionCount int) (middle, finish int, ok bool, err error) {
	return dynamicCourseSteps([]rune(html), []rune(script), hasQuestions, questionCount)
}

func dynamicCourseSteps(html, script []rune, hasQuestions bool, questionCount int) (int, int, bool, error) {
	questionBranch := search(questionBranchRE, script)
	selected := []rune{}
	if questionBranch != nil {
		blockEnd := jsBlockEnd(script, questionBranch.Index+questionBranch.Length)
		if hasQuestions {
			selected = append([]rune{}, sub(script, questionBranch.Index+questionBranch.Length, blockEnd)...)
		}
		chainEnd := blockEnd + 1
		if other := matchAt(elseBlockRE, from(script, chainEnd), 0); other != nil {
			begin := chainEnd + other.Length
			blockEnd = jsBlockEnd(script, begin)
			if !hasQuestions {
				selected = append([]rune{}, sub(script, begin, blockEnd)...)
			}
			chainEnd = blockEnd + 1
		}
		script = splice(script, questionBranch.Index, chainEnd, selected)
		for _, mutation := range findAll(classMutRE, selected) {
			cls := group1(mutation)
			btn := grp(mutation, 2)
			add := grp(mutation, 3)
			remove := grp(mutation, 4)
			unbound := search(offClickRE, script) != nil
			if !unbound {
				docRE := mustCompile(`\$\(document\)\.on\(["']click["']\s*,\s*["']\.`+regexp2.Escape(btn)+`["']`, regexp2.None)
				unbound = search(docRE, script) != nil
			}
			if !unbound {
				continue
			}
			for _, section := range findAll(sectionBlockRE, html) {
				if !containsStr(strings.Fields(group1(section)), cls) {
					continue
				}
				updated := replaceAll(classAttrRE, []rune(section.String()), func(m *regexp2.Match) string {
					classes := strings.Fields(group1(m))
					if containsStr(classes, btn) {
						removed := strings.Fields(remove)
						added := strings.Fields(add)
						nextClasses := make([]string, 0, len(classes)+len(added))
						for _, name := range classes {
							if !containsStr(removed, name) {
								nextClasses = append(nextClasses, name)
							}
						}
						nextClasses = append(nextClasses, added...)
						classes = nextClasses
					}
					return `class="` + strings.Join(classes, " ") + `"`
				})
				html = splice(html, section.Index, section.Index+section.Length, updated)
				break
			}
		}
	}
	if questionBranch != nil {
		for _, m := range findAll(removeClassRE, selected) {
			selectorList := group1(m)
			classes := grp(m, 2)
			if !containsStr(strings.Fields(classes), "btn-next") {
				continue
			}
			for _, selector := range strings.Split(selectorList, ",") {
				name := strings.TrimLeft(strings.TrimSpace(selector), ".")
				if name == "" || strings.HasPrefix(name, "page-") {
					continue
				}
				for _, section := range findAll(sectionBlockRE, html) {
					full := section.String()
					if !strings.Contains(full, `"`+name) && !strings.Contains(full, " "+name+" ") {
						continue
					}
					updated := replaceAll(classAttrRE, []rune(full), func(match *regexp2.Match) string {
						items := strings.Fields(group1(match))
						if !containsStr(items, name) {
							return match.String()
						}
						kept := make([]string, 0, len(items))
						for _, item := range items {
							if item != "btn-next" {
								kept = append(kept, item)
							}
						}
						return `class="` + strings.Join(kept, " ") + `"`
					})
					html = splice(html, section.Index, section.Index+section.Length, updated)
					break
				}
			}
		}
	}
	sections := pageSections(html)
	names := pageNames(sections)
	if search(btnFnRE, script) == nil {
		if !(strings.Contains(string(html), "btn-next-prev") && search(activeNextRE, script) != nil) {
			mid, fin, ok := directCourseSteps(html, script)
			return mid, fin, ok, nil
		}
		var numeric []string
		for _, name := range names {
			if fullMatch(pageNumRE, []rune(name)) != nil {
				numeric = append(numeric, name)
			}
		}
		endpoint := ""
		if hasQuestions {
			inserts := findAll(afterInsertRE, script)
			if len(inserts) > 0 {
				endpoint = group1(inserts[len(inserts)-1])
			}
		} else if finishPage := search(reciprocalAddRE, script); finishPage != nil {
			endpoint = group1(finishPage)
		}
		unconditionalNext := false
		if nextMethod := search(nextMethodRE, script); nextMethod != nil {
			nextBody := sub(script, nextMethod.Index+nextMethod.Length, jsBlockEnd(script, nextMethod.Index+nextMethod.Length))
			unconditionalNext = !strings.Contains(string(nextBody), "page-reciprocal") && search(traceNextRE, nextBody) != nil
		}
		if containsStr(numeric, endpoint) && !(unconditionalNext && !hasQuestions) {
			numeric = numeric[:indexOf(numeric, endpoint)+1]
		} else if hasQuestions && !containsStr(numeric, endpoint) && search(getQuestionsRE, script) != nil {
			return 0, 0, false, nil
		}
		add := 0
		if hasQuestions || unconditionalNext {
			add = 1
		}
		middle := len(numeric) + add
		if len(numeric) == 0 {
			return 0, 0, false, nil
		}
		return middle, middle + 1, true, nil
	}

	start := search(btnStartRE, script)
	script = replaceAll(btnCeBoxRE, script, func(m *regexp2.Match) string {
		box := grp(m, 2)
		name := box
		for i, sec := range sections {
			if hasClass(sec.body, box) {
				name = names[i]
				break
			}
		}
		return group1(m) + name + grp(m, 3)
	})
	ends := findAll(btnCeEndRE, script)
	var endGroup string
	hasEnd := false
	if len(ends) > 0 {
		endGroup = group1(ends[len(ends)-1])
		hasEnd = true
	}
	emptyGroup := ""
	hasEmpty := false
	if m := search(reciprocalAddRE, script); m != nil {
		emptyGroup = strings.TrimPrefix(group1(m), "page-")
		hasEmpty = true
	} else if m := search(reciprocalHTMLRE, html); m != nil {
		emptyGroup = group1(m)
		hasEmpty = true
	}
	dynamicQuestions := search(getQuestionsRE, script) != nil
	endpoint := ""
	hasEndpoint := false
	if hasQuestions && dynamicQuestions {
		if hasEnd {
			endpoint = endGroup
			hasEndpoint = true
		}
	} else if hasEmpty {
		endpoint = emptyGroup
		hasEndpoint = true
	}
	continuation := ""
	saveCallback := search(saveExamRE, script)
	if hasQuestions && saveCallback != nil {
		cb := sub(script, saveCallback.Index+saveCallback.Length, jsBlockEnd(script, saveCallback.Index+saveCallback.Length))
		if terminal := search(terminalRE, cb); terminal != nil {
			branchBody := sub(cb, terminal.Index+terminal.Length, jsBlockEnd(cb, terminal.Index+terminal.Length))
			if target := search(activePageRE, branchBody); target != nil && search(finishFnRE, branchBody) == nil {
				continuation = group1(target)
				if hasEmpty {
					endpoint = emptyGroup
					hasEndpoint = true
				} else {
					endpoint = ""
					hasEndpoint = false
				}
			}
		}
	}
	btnfn := search(btnFnDeclRE, script)
	staticEnd := ""
	staticOK := false
	for i, sec := range sections {
		if containsStr(strings.Fields(sec.classes), "page-reciprocal") {
			staticEnd = names[i]
			staticOK = true
			break
		}
	}
	if start == nil || (!hasEndpoint && !(staticOK && staticEnd != "")) || btnfn == nil {
		return 0, 0, false, nil
	}
	body := sub(script, btnfn.Index+btnfn.Length, jsBlockEnd(script, btnfn.Index+btnfn.Length))
	selectors := map[string]struct{}{".btn-start": {}, ".btn-ce": {}}
	for _, m := range findAll(btnFnSelRE, script) {
		selectors[group1(m)] = struct{}{}
	}
	deltas := map[string]int{}
	for selector := range selectors {
		selectedBody := body
		for {
			branch := search(branchRE, selectedBody)
			if branch == nil {
				break
			}
			begin := branch.Index + branch.Length
			blockEnd := jsBlockEnd(selectedBody, begin)
			var chosen []rune
			hasChosen := false
			if selectorIn(group1(branch), selector) {
				chosen = sub(selectedBody, begin, blockEnd)
				hasChosen = true
			}
			chainEnd := blockEnd + 1
			for {
				other := matchAt(elseBranchRE, from(selectedBody, chainEnd), 0)
				if other == nil {
					break
				}
				b2 := chainEnd + other.Length
				e2 := jsBlockEnd(selectedBody, b2)
				cond, ok := group(other, 1)
				if !hasChosen && (!ok || selectorIn(cond, selector)) {
					chosen = sub(selectedBody, b2, e2)
					hasChosen = true
				}
				chainEnd = e2 + 1
			}
			var mid []rune
			if hasChosen {
				mid = chosen
			}
			selectedBody = splice(selectedBody, branch.Index, chainEnd, mid)
		}
		deltas[selector] = len(findAll(traceNextRE, selectedBody)) - len(findAll(tracePrevRE, selectedBody))
	}
	startPage := "page-" + group1(start)
	lastPage := staticEnd
	if hasEndpoint {
		lastPage = "page-" + endpoint
	}
	if !dynamicQuestions && staticOK && staticEnd != "" {
		lastPage = staticEnd
	}
	if !containsStr(names, startPage) || !containsStr(names, lastPage) {
		return 0, 0, false, nil
	}
	first, last := indexOf(names, startPage), indexOf(names, lastPage)
	if first > last {
		return 0, 0, false, nil
	}
	middle := deltas[".btn-start"]
	jumps := videoCourseJumps(script)
	skipped := map[string]struct{}{}
	for i, sec := range sections {
		name := names[i]
		for _, jp := range jumps {
			idRE := mustCompile(`\bid=["']`+regexp2.Escape(jp.id)+`["']`, regexp2.None)
			if search(idRE, sec.body) != nil && containsStr(names, jp.target) {
				begin, stop := indexOf(names, name), indexOf(names, jp.target)
				if begin < stop {
					for _, n := range names[begin:stop] {
						skipped[n] = struct{}{}
					}
				}
			}
		}
	}
	bindings := findAll(bindingRE, script)
	mergeTargets := map[string][]string{}
	for _, binding := range bindings {
		source, target := grp(binding, 2), grp(binding, 3)
		g1 := group1(binding)
		if containsStr(names, source) && containsStr(names, target) && g1 != ".btn-start" && g1 != ".btn-ce" && g1 != ".btn-prev-start" {
			mergeTargets[target] = append(mergeTargets[target], source)
		}
	}
	for _, sources := range mergeTargets {
		sources = uniqueStr(sources)
		if len(sources) > 1 {
			allQuiet := true
			for _, source := range sources {
				if hasClass(sections[indexOf(names, source)].body, "btn-next") {
					allQuiet = false
					break
				}
			}
			if allQuiet {
				for _, source := range sources[1:] {
					skipped[source] = struct{}{}
				}
			}
		}
	}
	nestedSelectors := map[string]struct{}{}
	for _, helper := range findAll(oneParamFnRE, script) {
		helperBody := sub(script, helper.Index+helper.Length, jsBlockEnd(script, helper.Index+helper.Length))
		if search(parentsBoxRE, helperBody) != nil && search(traceNextRE, helperBody) != nil {
			callRE := mustCompile(regexp2.Escape(group1(helper))+`\(["']\.([^"']+)["']\)`, regexp2.None)
			for _, m := range findAll(callRE, script) {
				nestedSelectors[group1(m)] = struct{}{}
			}
		}
	}
	navSelectors := map[string]struct{}{"btn-next": {}}
	for _, nav := range findAll(navBindRE, script) {
		name := group1(nav)
		navBody := sub(script, nav.Index+nav.Length, jsBlockEnd(script, nav.Index+nav.Length))
		if name != "btn-at" && name != "btn-at01" && name != "btn-af" && search(traceNextRE, navBody) != nil &&
			(strings.HasPrefix(name, "btn-next") || search(parentsPageRE, navBody) != nil) {
			navSelectors[name] = struct{}{}
		}
	}
	for _, sec := range sections[first : last+1] {
		cls := strings.Fields(sec.classes)
		if (!(hasQuestions && dynamicQuestions) || continuation != "") && containsStr(cls, lastPage) {
			if len(nestedSelectors) > 0 {
				middle += countClassSet(sec.body, nestedSelectors) - 1
			}
			continue
		}
		sectionName := ""
		for _, name := range cls {
			if containsStr(names, name) {
				sectionName = name
				break
			}
		}
		if _, skip := skipped[sectionName]; skip {
			continue
		}
		autoVideo := false
		if video := search(videoTagRE, sec.body); video != nil {
			playerRE := mustCompile(`videojs\(["']`+regexp2.Escape(group1(video))+`["'][\s\S]*?function\s*\([^)]*\)\s*\{`, regexp2.None)
			if player := search(playerRE, script); player != nil {
				playerBody := sub(script, player.Index+player.Length, jsBlockEnd(script, player.Index+player.Length))
				autoVideo = search(activeExactRE, playerBody) != nil
			}
		}
		if !autoVideo && !hasClass(sec.body, "btn-next-end") {
			if anyClassSet(sec.body, navSelectors) {
				middle++
			}
		}
		middle += countClassSet(sec.body, nestedSelectors)
		page := ""
		for _, name := range cls {
			if fullMatch(pageNumRE, []rune(name)) != nil {
				page = name
				break
			}
		}
		for _, binding := range findAll(bindingRE, script) {
			g1, g2, g3 := group1(binding), grp(binding, 2), grp(binding, 3)
			excluded := g1 == ".btn-prev-start" || (dynamicQuestions && g1 == ".btn-ce")
			if g2 == page && !excluded && containsStr(names, g3) {
				pi := indexOf(names, page)
				if pi < 0 {
					return 0, 0, false, fmt.Errorf("%q is not in list", page)
				}
				if indexOf(names, g3) > pi {
					middle += deltas[g1]
				}
			}
		}
	}
	reached := map[string]struct{}{}
	for _, name := range names[first : last+1] {
		if _, skip := skipped[name]; !skip {
			reached[name] = struct{}{}
		}
	}
	for _, helper := range findAll(scenarioFnRE, script) {
		params := splitParams(grp(helper, 2))
		if len(params) < 2 {
			continue
		}
		callback := sub(script, helper.Index+helper.Length, jsBlockEnd(script, helper.Index+helper.Length))
		var targets []string
		for _, param := range params[1:] {
			activeRE := mustCompile(`\$\(\s*`+regexp2.Escape(param)+`\s*\)\.addClass\(["']page-active`, regexp2.None)
			if search(activeRE, callback) != nil {
				targets = append(targets, param)
			}
		}
		clickRE := mustCompile(`\$\(\s*`+regexp2.Escape(params[0])+`\s*\)\.click`, regexp2.None)
		if len(targets) == 0 || search(clickRE, callback) == nil {
			continue
		}
		count := len(findAll(traceNextRE, callback))
		sources := map[string]struct{}{}
		callRE := mustCompile(regexp2.Escape(group1(helper))+`\(([^()]*)\)`, regexp2.None)
		for _, call := range findAll(callRE, script) {
			args := splitArgs(group1(call))
			if len(args) != len(params) {
				continue
			}
			selector := strings.TrimLeft(args[0], ".")
			if _, nav := navSelectors[selector]; nav {
				continue
			}
			okDest := true
			var destinations []string
			for _, target := range targets {
				pi := indexOf(params, target)
				if pi < 0 || pi >= len(args) {
					okDest = false
					break
				}
				destinations = append(destinations, args[pi])
			}
			if !okDest {
				continue
			}
			allPages := true
			for _, value := range destinations {
				if fullMatch(dotPageRE, []rune(value)) == nil {
					allPages = false
					break
				}
			}
			if !allPages {
				continue
			}
			anyReached := false
			for _, value := range destinations {
				if _, ok := reached[strings.TrimLeft(value, ".")]; ok {
					anyReached = true
					break
				}
			}
			if !anyReached {
				continue
			}
			for i, sec := range sections {
				name := names[i]
				if _, ok := reached[name]; !ok {
					continue
				}
				if hasClass(sec.body, selector) {
					sources[name+"\x00"+strings.Join(destinations, "\x00")] = struct{}{}
				}
			}
		}
		middle += len(sources) * count
	}
	handlers := findAll(jqHandlerRE, script)
	for _, handler := range handlers {
		sel := group1(handler)
		if sel == ".btn-next" || sel == ".btn-prev" || sel == ".btn-af" {
			continue
		}
		callback := sub(script, handler.Index+handler.Length, jsBlockEnd(script, handler.Index+handler.Length))
		if search(callAPIRE, callback) == nil && strings.HasPrefix(sel, ".") {
			selSet := dotClasses(sel)
			var sourcePages []string
			if len(selSet) > 0 {
				for i, sec := range sections {
					if anyClassSet(sec.body, selSet) {
						sourcePages = append(sourcePages, names[i])
					}
				}
			}
			var targets []string
			for _, m := range findAll(activeExactRE, callback) {
				targets = append(targets, group1(m))
			}
			if len(sourcePages) == 1 && len(targets) > 0 {
				source := sourcePages[0]
				_, inReached := reached[source]
				if inReached && source != lastPage {
					si := indexOf(names, source)
					allNext := true
					for _, target := range targets {
						if !containsStr(names, target) || indexOf(names, target) != si+1 {
							allNext = false
							break
						}
					}
					if allNext && hasClass(sections[si].body, "btn-next") {
						middle--
					}
				}
			}
		}
		for _, call := range findAll(traceNextRE, callback) {
			var targets []string
			for _, m := range findAll(activeExactRE, sub(callback, 0, call.Index)) {
				targets = append(targets, group1(m))
			}
			if len(targets) > 0 {
				if _, ok := reached[targets[len(targets)-1]]; ok {
					repeats := 1
					for _, animation := range findAll(animateRE, callback) {
						aEnd := animation.Index + animation.Length
						if aEnd <= call.Index && call.Index < jsBlockEnd(callback, aEnd) {
							repeats *= countToken(html, group1(animation))
						}
					}
					middle += repeats
				}
			}
		}
	}
	delta := 0
	if hasQuestions && dynamicQuestions {
		delta = deltas[".btn-ce"] * len(ends)
	}
	if continuation != "" && saveCallback != nil {
		cb := sub(script, saveCallback.Index+saveCallback.Length, jsBlockEnd(script, saveCallback.Index+saveCallback.Length))
		middle += questionCount * len(findAll(traceNextRE, cb))
	}
	if search(slFnCallRE, script) != nil {
		inlineQuestions := len(findAll(slFnCallRE, script))
		if slfn := search(slFnDeclRE, script); slfn != nil {
			slBody := sub(script, slfn.Index+slfn.Length, jsBlockEnd(script, slfn.Index+slfn.Length))
			if correct := search(slCorrectRE, slBody); correct != nil {
				stop := jsBlockEnd(slBody, correct.Index+correct.Length)
				if other := matchAt(elseBlockRE, from(slBody, stop+1), 0); other != nil {
					end := stop + 1 + other.Length
					elseEnd := jsBlockEnd(slBody, end)
					slBody = concat(sub(slBody, 0, correct.Index), sub(slBody, correct.Index+correct.Length, stop), from(slBody, elseEnd+1))
				}
			}
			middle += inlineQuestions * len(findAll(traceNextRE, slBody))
		}
		if atHandler := search(atEachRE, script); atHandler != nil {
			cb := sub(script, atHandler.Index+atHandler.Length, jsBlockEnd(script, atHandler.Index+atHandler.Length))
			count := inlineQuestions
			if !strings.Contains(atHandler.String(), ".btn-at01") {
				count = inlineQuestions - 1
				if count < 0 {
					count = 0
				}
			}
			middle += count * len(findAll(traceNextRE, cb))
		}
	}
	if delta > 0 {
		middle += delta
	}
	finish := middle + 1
	if delta < 0 {
		finish = middle + delta + 1
	}
	return middle, finish, true, nil
}

func grp(m *regexp2.Match, n int) string {
	s, _ := group(m, n)
	return s
}

func selectorIn(cond, selector string) bool {
	for _, m := range findAll(buttonTestRE, []rune(cond)) {
		if group1(m) == selector {
			return true
		}
	}
	return false
}

func splitParams(s string) []string {
	parts := strings.Split(s, ",")
	for i, p := range parts {
		parts[i] = strings.TrimSpace(p)
	}
	return parts
}

func splitArgs(s string) []string {
	parts := strings.Split(s, ",")
	for i, p := range parts {
		parts[i] = strings.Trim(strings.TrimSpace(p), `"'`)
	}
	return parts
}

func dotClasses(selector string) map[string]struct{} {
	out := map[string]struct{}{}
	for _, part := range strings.Split(selector, ",") {
		part = strings.TrimSpace(part)
		if strings.HasPrefix(part, ".") {
			out[part[1:]] = struct{}{}
		}
	}
	return out
}

func countToken(fragment []rune, name string) int {
	n := 0
	for _, classes := range classLists(fragment) {
		if containsStr(classes, name) {
			n++
		}
	}
	return n
}

func concat(parts ...[]rune) []rune {
	var out []rune
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

type jump struct {
	id     string
	target string
}

func videoCourseJumps(script []rune) []jump {
	var jumps []jump
	hls := search(hlsFnRE, script)
	if hls == nil {
		return jumps
	}
	body := sub(script, hls.Index+hls.Length, jsBlockEnd(script, hls.Index+hls.Length))
	if search(endedRE, body) == nil || search(callAPIRE, body) != nil {
		return jumps
	}
	params := splitParams(group1(hls))
	targetArg := search(targetArgRE, body)
	fixed := search(fixedPageRE, body)
	order := map[string]int{}
	for _, call := range findAll(hlsCallRE, script) {
		target := ""
		if fixed != nil {
			target = group1(fixed)
		}
		if targetArg != nil && indexOf(params, group1(targetArg)) >= 0 {
			var args []string
			for _, m := range findAll(hlsArgRE, []rune(call.String())) {
				args = append(args, m.String())
			}
			idx := indexOf(params, group1(targetArg)) + 1
			if idx >= len(args) {
				continue
			}
			value := strings.Trim(args[idx], `"'`)
			if fullMatch(dotPageRE, []rune(value)) != nil {
				target = value[1:]
			} else {
				assignRE := mustCompile(`\b`+regexp2.Escape(value)+`\s*=\s*["']\.(page-\d+)["']`, regexp2.None)
				assignments := findAll(assignRE, script)
				if len(assignments) > 0 {
					target = group1(assignments[len(assignments)-1])
				}
			}
		}
		if target == "" {
			continue
		}
		id := group1(call)
		if i, ok := order[id]; ok {
			jumps[i].target = target
			continue
		}
		order[id] = len(jumps)
		jumps = append(jumps, jump{id: id, target: target})
	}
	return jumps
}

func directCourseSteps(html, script []rune) (int, int, bool) {
	actions := map[string]int{}
	for _, handler := range findAll(directHandlerRE, script) {
		selector, ok := group(handler, 1)
		if !ok || selector == "" {
			selector, _ = group(handler, 2)
		}
		hend := handler.Index + handler.Length
		body := sub(script, hend, jsBlockEnd(script, hend))
		count := len(findAll(traceNextRE, body))
		if count > 0 && selector != "btn-prev" && selector != "btn-next" {
			actions[selector] = count
		}
	}
	if search(traceFinishRE, script) == nil || len(actions) == 0 {
		return 0, 0, false
	}
	if strings.Contains(string(html), "btn-next-prev") {
		return 0, 0, false
	}
	middle := 0
	if search(btnNextEachRE, script) != nil {
		ordinary := 0
		for _, sec := range pageSections(html) {
			if containsStr(strings.Fields(sec.classes), "page-reciprocal") {
				continue
			}
			if hasClass(sec.body, "btn-next") {
				ordinary++
			}
		}
		for _, v := range actions {
			middle += v
		}
		middle += ordinary
	} else {
		if start := search(startBtnVarRE, script); start != nil {
			bindRE := mustCompile(`document\.querySelector\(`+regexp2.Escape(group1(start))+`\)\.addEventListener\(["']click["']\s*,\s*function\([^)]*\)\s*\{`, regexp2.None)
			if binding := search(bindRE, from(script, start.Index+start.Length)); binding != nil {
				offset := start.Index + start.Length + binding.Index + binding.Length
				body := sub(script, offset, jsBlockEnd(script, offset))
				body = stripNestedFunctions(body)
				actions["page-start-btn"] = len(findAll(traceNextRE, body))
			}
		}
		for _, v := range actions {
			middle += v
		}
	}
	return middle, middle + 1, true
}

func stripNestedFunctions(body []rune) []rune {
	nested := findAll(anonFnRE, body)
	for i := len(nested) - 1; i >= 0; i-- {
		n := nested[i]
		end := jsBlockEnd(body, n.Index+n.Length)
		body = splice(body, n.Index, end+1, nil)
	}
	return body
}

func QuestionTraceFlow(html, script string) (perQuestion, after int, err error) {
	return questionTraceFlow([]rune(html), []rune(script))
}

func questionTraceFlow(html, script []rune) (int, int, error) {
	save := search(saveExamRE, script)
	if save == nil {
		return 0, 0, nil
	}
	callback := sub(script, save.Index+save.Length, jsBlockEnd(script, save.Index+save.Length))
	perQuestion := len(findAll(traceNextRE, callback))
	terminal := search(terminalRE, callback)
	if terminal == nil {
		return perQuestion, 0, nil
	}
	body := sub(callback, terminal.Index+terminal.Length, jsBlockEnd(callback, terminal.Index+terminal.Length))
	target := search(activePageRE, body)
	if target == nil || search(finishFnRE, body) != nil {
		return perQuestion, 0, nil
	}
	after := 0
	reached := false
	want := group1(target)
	for _, section := range pageSections(html) {
		classes := strings.Fields(section.classes)
		if containsStr(classes, want) {
			reached = true
		}
		if reached && (containsStr(classes, "page-reciprocal") || containsStr(classes, "page-end")) {
			return perQuestion, after, nil
		}
		if reached && hasClass(section.body, "btn-next") {
			after++
		}
	}
	return 0, 0, errTrace
}

func CompletionTiming(script string, hasQuestions *bool) (finishFirst bool, delaySec float64, ok bool) {
	text := []rune(script)
	finishes := findAll(finishCallRE, text)
	if len(finishes) == 0 {
		return false, 0, false
	}
	type timer struct {
		start, end int
		delay      float64
	}
	var timers []timer
	for _, tm := range findAll(timeoutFnRE, text) {
		end := jsBlockEnd(text, tm.Index+tm.Length)
		if delay := matchAt(delayRE, from(text, end+1), 0); delay != nil {
			timers = append(timers, timer{tm.Index + tm.Length, end, parseMilli(group1(delay))})
		}
	}
	type span struct{ start, end int }
	var questionCallbacks []span
	for _, cb := range findAll(saveExamRE, text) {
		questionCallbacks = append(questionCallbacks, span{cb.Index + cb.Length, jsBlockEnd(text, cb.Index+cb.Length)})
	}
	for _, cb := range findAll(btnAtRE, text) {
		questionCallbacks = append(questionCallbacks, span{cb.Index + cb.Length, jsBlockEnd(text, cb.Index+cb.Length)})
	}
	hasCall := search(callAPIRE, text) != nil
	type timed struct {
		first bool
		delay float64
	}
	var timings []timed
	add := func(first bool, delay float64) {
		for _, t := range timings {
			if t.first == first && t.delay == delay {
				return
			}
		}
		timings = append(timings, timed{first, delay})
	}
	for _, finish := range finishes {
		inQuestions := false
		for _, cb := range questionCallbacks {
			if cb.start <= finish.Index && finish.Index < cb.end {
				inQuestions = true
				break
			}
		}
		if hasQuestions != nil && len(questionCallbacks) > 0 && inQuestions != *hasQuestions {
			continue
		}
		var containing []timer
		for _, tm := range timers {
			if tm.start <= finish.Index && finish.Index < tm.end {
				containing = append(containing, tm)
			}
		}
		winStart := finish.Index - 60
		if winStart < 0 {
			winStart = 0
		}
		inline := search(arrowEndRE, sub(text, winStart, finish.Index)) != nil
		var inlineDelay *float64
		if inline {
			if m := matchAt(delayRE, from(text, finish.Index+finish.Length), 0); m != nil {
				v := parseMilli(group1(m))
				inlineDelay = &v
			}
		}
		if len(containing) > 0 || inlineDelay != nil {
			delay := 0.0
			if inlineDelay != nil {
				delay = *inlineDelay
			} else {
				best := containing[0]
				bestSpan := best.end - best.start
				for _, tm := range containing[1:] {
					if span := tm.end - tm.start; span < bestSpan {
						best = tm
						bestSpan = span
					}
				}
				delay = best.delay
			}
			add(false, delay)
			continue
		}
		following := sub(text, finish.Index+finish.Length, finish.Index+finish.Length+250)
		prev := finish.Index - 250
		if prev < 0 {
			prev = 0
		}
		preceding := sub(text, prev, finish.Index)
		if search(traceFinishRE, following) != nil {
			add(true, 0)
		} else if search(traceFinishRE, preceding) != nil || !hasCall {
			add(false, 0)
		} else {
			return false, 0, false
		}
	}
	if len(timings) == 0 {
		return false, 0, false
	}
	first := timings[0].first
	delay := timings[0].delay
	for _, t := range timings[1:] {
		if t.first != first {
			return false, 0, false
		}
		if t.delay > delay {
			delay = t.delay
		}
	}
	return first, delay, true
}

func parseMilli(s string) float64 {
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		panic(err)
	}
	return v / 1000
}
