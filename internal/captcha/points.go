package captcha

import (
	"fmt"
	"image"
	"math"
	"strings"
)

// Candidate 是主图上的一个候选符号。
type Candidate struct {
	Center image.Point
	BBox   image.Rectangle
}

// DetectPoints 按提示图顺序返回 3 个点击点。缺失的点为 nil。
// base 是方向直方图距离，越小越像。Inf 表示该格没有模板。
func DetectPoints(prompt, main image.Image) (ordered [3]*image.Point, candidates []Candidate, base [3]float64) {
	if prompt == nil || main == nil {
		return
	}
	templates, _ := extractQueryTemplates(toGray(prompt))
	cands, _ := extractMainCandidates(toGray(main))
	for _, c := range cands {
		candidates = append(candidates, Candidate{
			Center: image.Point{X: c.cx, Y: c.cy},
			BBox:   image.Rect(c.x, c.y, c.x+c.w, c.y+c.h),
		})
	}
	if len(cands) == 0 {
		return
	}
	picked := assignByCost(templates, cands, &base)
	for i, idx := range picked {
		if idx < 0 {
			continue
		}
		p := image.Point{X: cands[idx].cx, Y: cands[idx].cy}
		ordered[i] = &p
	}
	return ordered, candidates, base
}

// assignByCost 给 3 个提示各选一个不重复的候选，使方向距离之和最小。
func assignByCost(templates [3]*grayImg, cands []mainCand, base *[3]float64) (picked [3]int) {
	for i := range picked {
		picked[i] = -1
		base[i] = math.Inf(1)
	}
	n := len(cands)
	if n == 0 {
		return
	}
	var cost [3][]float64
	var active [3]bool
	for i, tpl := range templates {
		if tpl == nil {
			continue
		}
		active[i] = true
		cost[i] = hogCosts(tpl, cands)
	}
	if n > 20 {
		used := make([]bool, n)
		for i := 0; i < 3; i++ {
			if !active[i] {
				continue
			}
			bestJ := -1
			best := math.Inf(1)
			for j := 0; j < n; j++ {
				if used[j] || cost[i][j] >= best {
					continue
				}
				best = cost[i][j]
				bestJ = j
			}
			if bestJ >= 0 {
				used[bestJ] = true
				picked[i] = bestJ
				base[i] = best
			}
		}
		return
	}
	bestSum := math.Inf(1)
	bestPick := [3]int{-1, -1, -1}
	var walk func(slot int, used uint32, sum float64, cur [3]int)
	walk = func(slot int, used uint32, sum float64, cur [3]int) {
		if slot == 3 {
			if sum < bestSum {
				bestSum = sum
				bestPick = cur
			}
			return
		}
		if !active[slot] {
			cur[slot] = -1
			walk(slot+1, used, sum, cur)
			return
		}
		placed := false
		for j := 0; j < n; j++ {
			bit := uint32(1) << uint(j)
			if used&bit != 0 {
				continue
			}
			placed = true
			cur[slot] = j
			walk(slot+1, used|bit, sum+cost[slot][j], cur)
		}
		if !placed {
			cur[slot] = -1
			walk(slot+1, used, sum+1e6, cur)
		}
	}
	walk(0, 0, 0, [3]int{-1, -1, -1})
	for i := 0; i < 3; i++ {
		if bestPick[i] >= 0 {
			picked[i] = bestPick[i]
			base[i] = cost[i][bestPick[i]]
		}
	}
	return
}

func formatPoints(ps [3]*image.Point) string {
	parts := make([]string, 3)
	for i, p := range ps {
		if p == nil {
			parts[i] = "None"
		} else {
			parts[i] = fmt.Sprintf("(%d, %d)", p.X, p.Y)
		}
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

type mainCand struct {
	cx, cy int
	x, y   int
	w, h   int
	norm   *grayImg
}

func extractQueryTemplates(prompt *grayImg) (templates [3]*grayImg, raws [3]*grayImg) {
	mask := &grayImg{w: prompt.w, h: prompt.h, pix: make([]uint8, len(prompt.pix))}
	for i, p := range prompt.pix {
		if p > 110 && p < 220 {
			mask.pix[i] = 255
		}
	}
	mask = morphClose(mask, 5)
	_, stats := connectedComponents(mask)
	sx, sy, sw, sh := 0, 0, prompt.w, prompt.h
	bestArea := -1
	for _, st := range stats {
		if st.area > bestArea && st.area > 100 {
			bestArea = st.area
			sx, sy, sw, sh = st.x, st.y, st.w, st.h
		}
	}
	strip := cropGray(prompt, sx, sy, sw, sh)
	widths := split3(strip.w)
	x := 0
	for i, cw := range widths {
		cell := cropGray(strip, x, 0, cw, strip.h)
		x += cw
		bw := otsuInv(cell)
		zeroBorder(bw, 2)
		bw = morphOpen(bw, 2)
		raws[i] = bw
		templates[i] = normalizeMask(bw, 48, 34)
	}
	return templates, raws
}

func split3(w int) [3]int {
	base := w / 3
	rem := w % 3
	var out [3]int
	for i := 0; i < 3; i++ {
		out[i] = base
		if i < rem {
			out[i]++
		}
	}
	return out
}

func zeroBorder(img *grayImg, n int) {
	w, h := img.w, img.h
	if w == 0 || h == 0 || n <= 0 {
		return
	}
	for y := 0; y < h && y < n; y++ {
		for x := 0; x < w; x++ {
			img.pix[y*w+x] = 0
		}
	}
	for y := h - n; y < h; y++ {
		if y < 0 {
			continue
		}
		for x := 0; x < w; x++ {
			img.pix[y*w+x] = 0
		}
	}
	for y := 0; y < h; y++ {
		for x := 0; x < n && x < w; x++ {
			img.pix[y*w+x] = 0
		}
		for x := w - n; x < w; x++ {
			if x >= 0 {
				img.pix[y*w+x] = 0
			}
		}
	}
}

func extractMainCandidates(main *grayImg) ([]mainCand, *grayImg) {
	adaptive := adaptiveInvGaussian(main)
	global := &grayImg{w: main.w, h: main.h, pix: make([]uint8, len(main.pix))}
	for i, p := range main.pix {
		// 图标笔画接近纯黑。90 会把照片里的暗部收成候选，压过真正的图标。
		if p < 45 {
			global.pix[i] = 255
		}
	}
	symbol := &grayImg{w: main.w, h: main.h, pix: make([]uint8, len(main.pix))}
	for i := range symbol.pix {
		if adaptive.pix[i] != 0 && global.pix[i] != 0 {
			symbol.pix[i] = 255
		}
	}
	symbol = morphClose(symbol, 3)
	symbol = morphOpen(symbol, 2)
	labels, stats := connectedComponents(symbol)
	var cands []mainCand
	var kept []ccStat
	for _, st := range stats {
		if st.area < 150 || st.area > 6000 {
			continue
		}
		if st.w < 20 || st.h < 20 {
			continue
		}
		if float64(st.w)/float64(maxInt(st.h, 1)) > 3 || float64(st.h)/float64(maxInt(st.w, 1)) > 3 {
			continue
		}
		kept = append(kept, st)
		comp := &grayImg{w: st.w, h: st.h, pix: make([]uint8, st.w*st.h)}
		for y := 0; y < st.h; y++ {
			for x := 0; x < st.w; x++ {
				if labels[(st.y+y)*main.w+(st.x+x)] == st.label {
					comp.pix[y*st.w+x] = 255
				}
			}
		}
		norm := normalizeMask(comp, 48, 34)
		if norm == nil {
			continue
		}
		cands = append(cands, mainCand{
			cx: int(st.cx), cy: int(st.cy),
			x: st.x, y: st.y, w: st.w, h: st.h,
			norm: norm,
		})
	}
	cands = append(cands, mergeTouching(symbol, labels, kept, 6)...)
	return cands, symbol
}

// mergeTouching 把外接框相距不超过 gap 的笔画合成一枚图标。点选图标常被拆成水滴和底座。
func mergeTouching(symbol *grayImg, labels []int, stats []ccStat, gap int) []mainCand {
	n := len(stats)
	if n < 2 {
		return nil
	}
	parent := make([]int, n)
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(a int) int {
		for parent[a] != a {
			parent[a] = parent[parent[a]]
			a = parent[a]
		}
		return a
	}
	union := func(a, b int) {
		ra, rb := find(a), find(b)
		if ra != rb {
			parent[rb] = ra
		}
	}
	touch := func(a, b ccStat) bool {
		return a.x-gap < b.x+b.w && b.x-gap < a.x+a.w && a.y-gap < b.y+b.h && b.y-gap < a.y+a.h
	}
	for i := 0; i < n; i++ {
		for j := i + 1; j < n; j++ {
			if touch(stats[i], stats[j]) {
				union(i, j)
			}
		}
	}
	grouped := map[int][]int{}
	var roots []int
	for i := range stats {
		r := find(i)
		if _, ok := grouped[r]; !ok {
			roots = append(roots, r)
		}
		grouped[r] = append(grouped[r], i)
	}
	var out []mainCand
	for _, r := range roots {
		g := grouped[r]
		if len(g) < 2 {
			continue
		}
		x1, y1 := symbol.w, symbol.h
		x2, y2 := 0, 0
		var area float64
		var sx, sy float64
		want := map[int]bool{}
		for _, i := range g {
			st := stats[i]
			want[st.label] = true
			if st.x < x1 {
				x1 = st.x
			}
			if st.y < y1 {
				y1 = st.y
			}
			if st.x+st.w > x2 {
				x2 = st.x + st.w
			}
			if st.y+st.h > y2 {
				y2 = st.y + st.h
			}
			area += float64(st.area)
			sx += st.cx * float64(st.area)
			sy += st.cy * float64(st.area)
		}
		w, h := x2-x1, y2-y1
		if w < 20 || h < 20 || area < 150 || area > 6000 {
			continue
		}
		if float64(w)/float64(h) > 3 || float64(h)/float64(w) > 3 {
			continue
		}
		comp := &grayImg{w: w, h: h, pix: make([]uint8, w*h)}
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				if want[labels[(y1+y)*symbol.w+(x1+x)]] {
					comp.pix[y*w+x] = 255
				}
			}
		}
		norm := normalizeMask(comp, 48, 34)
		if norm == nil {
			continue
		}
		out = append(out, mainCand{
			cx: int(sx / area), cy: int(sy / area),
			x: x1, y: y1, w: w, h: h,
			norm: norm,
		})
	}
	return out
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
