package captcha

import (
	"math"
	"runtime"
	"sort"
	"sync"
)

type grayImg struct {
	w, h int
	pix  []uint8
}

func cropGray(src *grayImg, x, y, w, h int) *grayImg {
	if w < 0 {
		w = 0
	}
	if h < 0 {
		h = 0
	}
	out := &grayImg{w: w, h: h, pix: make([]uint8, w*h)}
	for yy := 0; yy < h; yy++ {
		sy := y + yy
		if sy < 0 || sy >= src.h {
			continue
		}
		for xx := 0; xx < w; xx++ {
			sx := x + xx
			if sx < 0 || sx >= src.w {
				continue
			}
			out.pix[yy*w+xx] = src.pix[sy*src.w+sx]
		}
	}
	return out
}

// OpenCV resize(INTER_NEAREST) 用 floor(i / (dst/src))，不是 floor(i*src/dst)。
func nearestIndex(dstPos, srcN, dstN int) int {
	if srcN <= 0 || dstN <= 0 {
		return 0
	}
	fx := float64(dstN) / float64(srcN)
	ifx := 1.0 / fx
	sx := int(math.Floor(float64(dstPos) * ifx))
	if sx < 0 {
		return 0
	}
	if sx >= srcN {
		return srcN - 1
	}
	return sx
}

func resizeNearest(src *grayImg, dw, dh int) *grayImg {
	if dw < 1 {
		dw = 1
	}
	if dh < 1 {
		dh = 1
	}
	out := &grayImg{w: dw, h: dh, pix: make([]uint8, dw*dh)}
	if src.w == 0 || src.h == 0 {
		return out
	}
	for y := 0; y < dh; y++ {
		sy := nearestIndex(y, src.h, dh)
		for x := 0; x < dw; x++ {
			sx := nearestIndex(x, src.w, dw)
			out.pix[y*dw+x] = src.pix[sy*src.w+sx]
		}
	}
	return out
}

func roundToEven(x float64) int {
	return int(math.RoundToEven(x))
}

func normalizeMask(mask *grayImg, canvasSize, symbolSize int) *grayImg {
	if mask == nil {
		return nil
	}
	x1, y1, x2, y2, ok := foregroundBox(mask)
	if !ok {
		return nil
	}
	crop := cropGray(mask, x1, y1, x2-x1, y2-y1)
	h, w := crop.h, crop.w
	m := h
	if w > m {
		m = w
	}
	if m == 0 {
		return nil
	}
	scale := float64(symbolSize) / float64(m)
	newW := roundToEven(float64(w) * scale)
	newH := roundToEven(float64(h) * scale)
	if newW < 1 {
		newW = 1
	}
	if newH < 1 {
		newH = 1
	}
	resized := resizeNearest(crop, newW, newH)
	canvas := &grayImg{w: canvasSize, h: canvasSize, pix: make([]uint8, canvasSize*canvasSize)}
	oy := (canvasSize - newH) / 2
	ox := (canvasSize - newW) / 2
	for y := 0; y < newH; y++ {
		for x := 0; x < newW; x++ {
			canvas.pix[(oy+y)*canvasSize+(ox+x)] = resized.pix[y*newW+x]
		}
	}
	return canvas
}

func foregroundBox(mask *grayImg) (x1, y1, x2, y2 int, ok bool) {
	x1, y1 = mask.w, mask.h
	x2, y2 = -1, -1
	for y := 0; y < mask.h; y++ {
		row := y * mask.w
		for x := 0; x < mask.w; x++ {
			if mask.pix[row+x] == 0 {
				continue
			}
			if x < x1 {
				x1 = x
			}
			if y < y1 {
				y1 = y
			}
			if x > x2 {
				x2 = x
			}
			if y > y2 {
				y2 = y
			}
		}
	}
	if x2 < 0 {
		return 0, 0, 0, 0, false
	}
	return x1, y1, x2 + 1, y2 + 1, true
}

func cropForeground(mask *grayImg) *grayImg {
	x1, y1, x2, y2, ok := foregroundBox(mask)
	if !ok {
		return nil
	}
	return cropGray(mask, x1, y1, x2-x1, y2-y1)
}

func rotateMask(mask *grayImg, angle float64) *grayImg {
	h, w := mask.h, mask.w
	cx := float64(w) / 2
	cy := float64(h) / 2
	theta := angle * math.Pi / 180
	alpha := math.Cos(theta)
	beta := math.Sin(theta)
	tx := (1-alpha)*cx - beta*cy
	ty := beta*cx + (1-alpha)*cy
	a, b := alpha, beta
	c, d := -beta, alpha
	det := a*d - b*c
	ia, ib := d/det, -b/det
	ic, id := -c/det, a/det
	itx := -(ia*tx + ib*ty)
	ity := -(ic*tx + id*ty)
	out := &grayImg{w: w, h: h, pix: make([]uint8, w*h)}
	for y := 0; y < h; y++ {
		fy := float64(y)
		for x := 0; x < w; x++ {
			fx := float64(x)
			sx := ia*fx + ib*fy + itx
			sy := ic*fx + id*fy + ity
			ix := roundToEven(sx)
			iy := roundToEven(sy)
			if ix >= 0 && iy >= 0 && ix < w && iy < h {
				out.pix[y*w+x] = mask.pix[iy*w+ix]
			}
		}
	}
	return out
}

// hogCosts 是每个候选和提示的方向直方图距离，越小越像。提示只旋转一次。
func hogCosts(query *grayImg, cands []mainCand) []float64 {
	out := make([]float64, len(cands))
	for i := range out {
		out[i] = math.Inf(1)
	}
	if query == nil {
		return out
	}
	var rots [][]float64
	for angle := -90; angle <= 90; angle += 5 {
		rot := query
		if angle != 0 {
			rot = rotateMask(query, float64(angle))
		}
		rots = append(rots, hogVec(rot))
	}
	for j := range cands {
		if cands[j].norm == nil {
			continue
		}
		cb := hogVec(cands[j].norm)
		best := math.Inf(1)
		for _, rv := range rots {
			if d := hogL2(rv, cb); d < best {
				best = d
			}
		}
		out[j] = best
	}
	return out
}

func hogVec(m *grayImg) []float64 {
	const bins = 8
	cell := 16
	if m.w < 32 || m.h < 32 {
		cell = m.w / 3
		if h := m.h / 3; h < cell {
			cell = h
		}
		if cell < 1 {
			cell = 1
		}
	}
	gw := m.w / cell
	gh := m.h / cell
	if gw < 1 || gh < 1 {
		return nil
	}
	out := make([]float64, gw*gh*bins)
	for y := 1; y < m.h-1; y++ {
		for x := 1; x < m.w-1; x++ {
			gx := int(m.pix[y*m.w+x+1]) - int(m.pix[y*m.w+x-1])
			gy := int(m.pix[(y+1)*m.w+x]) - int(m.pix[(y-1)*m.w+x])
			mag := math.Hypot(float64(gx), float64(gy))
			if mag < 1 {
				continue
			}
			ang := math.Atan2(float64(gy), float64(gx))
			if ang < 0 {
				ang += math.Pi
			}
			b := int(ang / math.Pi * float64(bins))
			if b < 0 {
				b = 0
			}
			if b >= bins {
				b = bins - 1
			}
			cx := x / cell
			cy := y / cell
			if cx >= gw {
				cx = gw - 1
			}
			if cy >= gh {
				cy = gh - 1
			}
			out[(cy*gw+cx)*bins+b] += mag
		}
	}
	var s float64
	for _, v := range out {
		s += v * v
	}
	s = math.Sqrt(s)
	if s > 0 {
		for i := range out {
			out[i] /= s
		}
	}
	return out
}

func hogL2(a, b []float64) float64 {
	if len(a) == 0 || len(a) != len(b) {
		return math.Inf(1)
	}
	var s float64
	for i := range a {
		d := a[i] - b[i]
		s += d * d
	}
	return math.Sqrt(s)
}

func countNonZero(m *grayImg) int {
	n := 0
	for _, p := range m.pix {
		if p != 0 {
			n++
		}
	}
	return n
}

func linspace(start, stop float64, n int) []float64 {
	out := make([]float64, n)
	if n == 1 {
		out[0] = stop
		return out
	}
	step := (stop - start) / float64(n-1)
	for i := 0; i < n-1; i++ {
		out[i] = start + float64(i)*step
	}
	out[n-1] = stop
	return out
}

type templateHit struct {
	score float64
	scale float64
	angle float64
	x, y  int
}

func locateWithTemplate(query, main *grayImg) (float64, *pt) {
	crop := cropForeground(query)
	if crop == nil || crop.h < 10 || crop.w < 10 {
		return -1, nil
	}
	mul := 1
	searchMain, searchCrop := main, crop
	if main.w >= 160 && main.h >= 160 && crop.w >= 16 && crop.h >= 16 {
		sm, sc := shrinkMax2(main), shrinkMax2(crop)
		if sm.w >= 16 && sm.h >= 16 && sc.w >= 8 && sc.h >= 8 {
			searchMain, searchCrop, mul = sm, sc, 2
		}
	}
	minPx := 40
	if mul == 2 {
		minPx = 10
	}
	// 粗搜在半分辨率上留 3 个彼此分开的峰，再用全分辨率在峰周围核对。
	peaks := searchPeaks(searchCrop, searchMain, linspace(1.1, 3.4, 6), []float64{-90, -60, -30, 0, 30, 60, 90}, minPx, 3)
	if len(peaks) == 0 {
		return -1, nil
	}
	bestScore := -1.0
	var bestPt *pt
	for i := range peaks {
		score, p := refinePeak(crop, main, peaks[i], mul)
		if p != nil && score > bestScore {
			bestScore = score
			bestPt = p
		}
	}
	if bestPt != nil {
		return bestScore, bestPt
	}
	top := peaks[0]
	return top.score, &pt{top.x * mul, top.y * mul}
}

// 半分辨率上的尺度比和全分辨率相同，因为查询图和主图一起缩小。
func refinePeak(crop, main *grayImg, peak templateHit, mul int) (float64, *pt) {
	scale := peak.scale
	cx := peak.x * mul
	cy := peak.y * mul
	tw := roundToEven(float64(crop.w) * scale)
	th := roundToEven(float64(crop.h) * scale)
	if tw < 8 {
		tw = 8
	}
	if th < 8 {
		th = 8
	}
	halfW := tw + mul*8
	halfH := th + mul*8
	x0 := cx - halfW
	y0 := cy - halfH
	win := cropGray(main, x0, y0, halfW*2, halfH*2)
	fine := searchTemplates(crop, win,
		[]float64{scale * 0.85, scale, scale * 1.15},
		[]float64{peak.angle - 15, peak.angle, peak.angle + 15}, 40)
	if fine == nil {
		return -1, nil
	}
	return fine.score, &pt{x0 + fine.x, y0 + fine.y}
}

func searchPeaks(crop, main *grayImg, scales, angles []float64, minPx, limit int) []templateHit {
	if limit < 1 {
		limit = 1
	}
	type pose struct {
		scale, angle float64
		rotated      *grayImg
	}
	var poses []pose
	for _, scale := range scales {
		if scale <= 0 {
			continue
		}
		newW := roundToEven(float64(crop.w) * scale)
		newH := roundToEven(float64(crop.h) * scale)
		if newW < 8 {
			newW = 8
		}
		if newH < 8 {
			newH = 8
		}
		base := resizeNearest(crop, newW, newH)
		for _, angle := range angles {
			rotated := cropForeground(rotateMask(base, angle))
			if rotated == nil || rotated.h >= main.h || rotated.w >= main.w || countNonZero(rotated) < minPx {
				continue
			}
			poses = append(poses, pose{scale: scale, angle: angle, rotated: rotated})
		}
	}
	hits := make([]templateHit, len(poses))
	valid := make([]bool, len(poses))
	workers := runtime.GOMAXPROCS(0)
	if workers > len(poses) {
		workers = len(poses)
	}
	if workers < 1 {
		workers = 1
	}
	jobs := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				p := poses[i]
				score, x, y, ok := matchTemplate(main.pix, p.rotated.pix, main.w, main.h, p.rotated.w, p.rotated.h)
				if !ok {
					continue
				}
				hits[i] = templateHit{
					score: score,
					scale: p.scale,
					angle: p.angle,
					x:     x + p.rotated.w/2,
					y:     y + p.rotated.h/2,
				}
				valid[i] = true
			}
		}()
	}
	for i := range poses {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	var peaks []templateHit
	for i := range hits {
		if valid[i] {
			peaks = insertPeak(peaks, hits[i], limit, 18)
		}
	}
	return peaks
}

func insertPeak(peaks []templateHit, hit templateHit, limit, minDist int) []templateHit {
	for i, p := range peaks {
		if math.Hypot(float64(p.x-hit.x), float64(p.y-hit.y)) < float64(minDist) {
			if hit.score > p.score {
				peaks[i] = hit
				sortPeaks(peaks)
			}
			return peaks
		}
	}
	peaks = append(peaks, hit)
	sortPeaks(peaks)
	if len(peaks) > limit {
		peaks = peaks[:limit]
	}
	return peaks
}

func sortPeaks(peaks []templateHit) {
	sort.Slice(peaks, func(i, j int) bool { return peaks[i].score > peaks[j].score })
}

func searchTemplates(crop, main *grayImg, scales, angles []float64, minPx int) *templateHit {
	peaks := searchPeaks(crop, main, scales, angles, minPx, 1)
	if len(peaks) == 0 {
		return nil
	}
	hit := peaks[0]
	return &hit
}

// scoreCandidates 返回每个候选的全分辨率相关分。锁定候选和未进入前 4 名的为 -1。
func scoreCandidates(query, main *grayImg, cands []mainCand, locked []bool) []float64 {
	out := make([]float64, len(cands))
	for i := range out {
		out[i] = -1
	}
	if query == nil || main == nil {
		return out
	}
	crop := cropForeground(query)
	if crop == nil || crop.w < 10 || crop.h < 10 {
		return out
	}
	searchCrop, searchMain := crop, main
	div := 1
	if main.w >= 160 && main.h >= 160 && crop.w >= 16 && crop.h >= 16 {
		sm, sc := shrinkMax2(main), shrinkMax2(crop)
		if sm.w >= 16 && sm.h >= 16 && sc.w >= 8 && sc.h >= 8 {
			searchMain, searchCrop, div = sm, sc, 2
		}
	}
	minPx := 40
	if div == 2 {
		minPx = 10
	}
	best := make([]templateHit, len(cands))
	for i := range best {
		best[i].score = -1
	}
	for _, scale := range linspace(1.1, 3.4, 6) {
		if scale <= 0 {
			continue
		}
		newW := roundToEven(float64(searchCrop.w) * scale)
		newH := roundToEven(float64(searchCrop.h) * scale)
		if newW < 8 {
			newW = 8
		}
		if newH < 8 {
			newH = 8
		}
		base := resizeNearest(searchCrop, newW, newH)
		for _, angle := range []float64{-90, -60, -30, 0, 30, 60, 90} {
			rotated := cropForeground(rotateMask(base, angle))
			if rotated == nil || rotated.w >= searchMain.w || rotated.h >= searchMain.h || countNonZero(rotated) < minPx {
				continue
			}
			for idx, c := range cands {
				if idx < len(locked) && locked[idx] {
					continue
				}
				hx := c.cx / div
				hy := c.cy / div
				s := nccWindow(searchMain, rotated, hx-rotated.w/2, hy-rotated.h/2, 6)
				if s > best[idx].score {
					best[idx].score = s
					best[idx].scale = scale
					best[idx].angle = angle
				}
			}
		}
	}
	order := make([]int, 0, len(cands))
	for i := range cands {
		if best[i].score < 0 {
			continue
		}
		order = append(order, i)
	}
	sort.Slice(order, func(i, j int) bool { return best[order[i]].score > best[order[j]].score })
	if len(order) > 4 {
		order = order[:4]
	}
	for _, idx := range order {
		out[idx] = verifyCandidate(crop, main, cands[idx], best[idx].scale, best[idx].angle)
	}
	return out
}

func verifyCandidate(crop, main *grayImg, c mainCand, scale, angle float64) float64 {
	best := -1.0
	for _, sc := range []float64{scale * 0.85, scale, scale * 1.15} {
		if sc <= 0 {
			continue
		}
		newW := roundToEven(float64(crop.w) * sc)
		newH := roundToEven(float64(crop.h) * sc)
		if newW < 8 {
			newW = 8
		}
		if newH < 8 {
			newH = 8
		}
		base := resizeNearest(crop, newW, newH)
		for _, ang := range []float64{angle - 15, angle, angle + 15} {
			rotated := cropForeground(rotateMask(base, ang))
			if rotated == nil || countNonZero(rotated) < 40 {
				continue
			}
			s := nccWindow(main, rotated, c.cx-rotated.w/2, c.cy-rotated.h/2, 8)
			if s > best {
				best = s
			}
		}
	}
	return best
}

func nccWindow(img, tpl *grayImg, ox, oy, rad int) float64 {
	if img == nil || tpl == nil || tpl.w < 1 || tpl.h < 1 || rad < 0 {
		return -1
	}
	x0 := ox - rad
	y0 := oy - rad
	w := tpl.w + rad*2
	h := tpl.h + rad*2
	if x0 >= img.w || y0 >= img.h || x0+w <= 0 || y0+h <= 0 {
		return -1
	}
	patch := cropGray(img, x0, y0, w, h)
	score, _, _, ok := matchTemplate(patch.pix, tpl.pix, patch.w, patch.h, tpl.w, tpl.h)
	if !ok {
		return -1
	}
	return score
}

func shrinkMax2(src *grayImg) *grayImg {
	w, h := src.w/2, src.h/2
	if w < 1 || h < 1 {
		return src
	}
	out := &grayImg{w: w, h: h, pix: make([]uint8, w*h)}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := (y*2)*src.w + x*2
			v := src.pix[i]
			if src.pix[i+1] > v {
				v = src.pix[i+1]
			}
			if src.pix[i+src.w] > v {
				v = src.pix[i+src.w]
			}
			if src.pix[i+src.w+1] > v {
				v = src.pix[i+src.w+1]
			}
			out.pix[y*w+x] = v
		}
	}
	return out
}

type pt struct{ x, y int }

// 模板方差为 0 时相关没有定义。OpenCV 会整幅给出 1，那个峰值落在左上角，不能当命中。
// 窗口方差为 0 时分数按 0。
func matchTemplate(img, tpl []uint8, iw, ih, tw, th int) (float64, int, int, bool) {
	if tw < 1 || th < 1 || tw > iw || th > ih {
		return -1, 0, 0, false
	}
	n := float64(tw * th)
	var sumT, sumT2 float64
	for _, v := range tpl {
		fv := float64(v)
		sumT += fv
		sumT2 += fv * fv
	}
	sumT2c := sumT2 - sumT*sumT/n
	if sumT2c < 1e-8 {
		return -1, 0, 0, false
	}
	ops := int64(iw-tw+1) * int64(ih-th+1) * int64(tw) * int64(th)
	if ops <= 8_000_000 {
		return matchDirect(img, tpl, iw, ih, tw, th, sumT, sumT2c, n)
	}
	return matchFFT(img, tpl, iw, ih, tw, th, sumT, sumT2c, n)
}

func matchDirect(img, tpl []uint8, iw, ih, tw, th int, sumT, sumT2c, n float64) (float64, int, int, bool) {
	sumI, sumI2 := integrals(img, iw, ih)
	stride := iw + 1
	best := -1.0
	bx, by := 0, 0
	found := false
	for y := 0; y <= ih-th; y++ {
		for x := 0; x <= iw-tw; x++ {
			si := rectSum(sumI, stride, x, y, tw, th)
			si2 := rectSum(sumI2, stride, x, y, tw, th)
			si2c := si2 - si*si/n
			score := 0.0
			if si2c >= 1e-8 {
				var numer float64
				for ty := 0; ty < th; ty++ {
					row := (y+ty)*iw + x
					trow := ty * tw
					for tx := 0; tx < tw; tx++ {
						numer += float64(img[row+tx]) * float64(tpl[trow+tx])
					}
				}
				numer -= si * sumT / n
				score = numer / math.Sqrt(sumT2c*si2c)
			}
			if !found || score > best {
				best = score
				bx, by = x, y
				found = true
			}
		}
	}
	return best, bx, by, found
}

func integrals(pix []uint8, w, h int) (sum, sum2 []float64) {
	stride := w + 1
	sum = make([]float64, stride*(h+1))
	sum2 = make([]float64, stride*(h+1))
	for y := 0; y < h; y++ {
		var rs, rs2 float64
		for x := 0; x < w; x++ {
			v := float64(pix[y*w+x])
			rs += v
			rs2 += v * v
			sum[(y+1)*stride+x+1] = sum[y*stride+x+1] + rs
			sum2[(y+1)*stride+x+1] = sum2[y*stride+x+1] + rs2
		}
	}
	return sum, sum2
}

func rectSum(ii []float64, stride, x, y, w, h int) float64 {
	x2, y2 := x+w, y+h
	return ii[y2*stride+x2] - ii[y*stride+x2] - ii[y2*stride+x] + ii[y*stride+x]
}

func matchFFT(img, tpl []uint8, iw, ih, tw, th int, sumT, sumT2c, n float64) (float64, int, int, bool) {
	pw := nextPow2(iw + tw - 1)
	ph := nextPow2(ih + th - 1)
	specI := make([]complex128, pw*ph)
	specT := make([]complex128, pw*ph)
	for y := 0; y < ih; y++ {
		row := y * pw
		src := y * iw
		for x := 0; x < iw; x++ {
			specI[row+x] = complex(float64(img[src+x]), 0)
		}
	}
	for y := 0; y < th; y++ {
		row := y * pw
		src := y * tw
		for x := 0; x < tw; x++ {
			specT[row+x] = complex(float64(tpl[src+x]), 0)
		}
	}
	fft2(specI, pw, ph, false)
	fft2(specT, pw, ph, false)
	for i := range specI {
		specI[i] *= cmplxConj(specT[i])
	}
	fft2(specI, pw, ph, true)
	sumI, sumI2 := integrals(img, iw, ih)
	stride := iw + 1
	best := -1.0
	bx, by := 0, 0
	found := false
	for y := 0; y <= ih-th; y++ {
		for x := 0; x <= iw-tw; x++ {
			si := rectSum(sumI, stride, x, y, tw, th)
			si2 := rectSum(sumI2, stride, x, y, tw, th)
			si2c := si2 - si*si/n
			score := 0.0
			if si2c >= 1e-8 {
				numer := real(specI[y*pw+x]) - si*sumT/n
				score = numer / math.Sqrt(sumT2c*si2c)
			}
			if !found || score > best {
				best = score
				bx, by = x, y
				found = true
			}
		}
	}
	return best, bx, by, found
}

func cmplxConj(v complex128) complex128 {
	return complex(real(v), -imag(v))
}

func nextPow2(n int) int {
	p := 1
	for p < n {
		p <<= 1
	}
	return p
}

func fft2(a []complex128, w, h int, invert bool) {
	row := make([]complex128, w)
	for y := 0; y < h; y++ {
		copy(row, a[y*w:(y+1)*w])
		fft1(row, invert)
		copy(a[y*w:(y+1)*w], row)
	}
	col := make([]complex128, h)
	for x := 0; x < w; x++ {
		for y := 0; y < h; y++ {
			col[y] = a[y*w+x]
		}
		fft1(col, invert)
		for y := 0; y < h; y++ {
			a[y*w+x] = col[y]
		}
	}
}

func dilate(src *grayImg, kw, kh int) *grayImg {
	ax, ay := kw/2, kh/2
	out := &grayImg{w: src.w, h: src.h, pix: make([]uint8, src.w*src.h)}
	for y := 0; y < src.h; y++ {
		for x := 0; x < src.w; x++ {
			var m uint8
			for ky := 0; ky < kh; ky++ {
				yy := y + ky - ay
				if yy < 0 || yy >= src.h {
					continue
				}
				for kx := 0; kx < kw; kx++ {
					xx := x + kx - ax
					if xx < 0 || xx >= src.w {
						continue
					}
					v := src.pix[yy*src.w+xx]
					if v > m {
						m = v
					}
				}
			}
			out.pix[y*src.w+x] = m
		}
	}
	return out
}

func erode(src *grayImg, kw, kh int) *grayImg {
	ax, ay := kw/2, kh/2
	out := &grayImg{w: src.w, h: src.h, pix: make([]uint8, src.w*src.h)}
	for y := 0; y < src.h; y++ {
		for x := 0; x < src.w; x++ {
			m := uint8(255)
			for ky := 0; ky < kh; ky++ {
				yy := y + ky - ay
				if yy < 0 || yy >= src.h {
					continue
				}
				for kx := 0; kx < kw; kx++ {
					xx := x + kx - ax
					if xx < 0 || xx >= src.w {
						continue
					}
					v := src.pix[yy*src.w+xx]
					if v < m {
						m = v
					}
				}
			}
			out.pix[y*src.w+x] = m
		}
	}
	return out
}

func morphClose(src *grayImg, k int) *grayImg { return erode(dilate(src, k, k), k, k) }
func morphOpen(src *grayImg, k int) *grayImg  { return dilate(erode(src, k, k), k, k) }

func otsuInv(src *grayImg) *grayImg {
	var hist [256]int
	for _, p := range src.pix {
		hist[p]++
	}
	total := len(src.pix)
	thr := 0
	if total > 0 {
		scale := 1.0 / float64(total)
		var mu float64
		for i := 0; i < 256; i++ {
			mu += float64(i * hist[i])
		}
		mu *= scale
		mu1 := 0.0
		q1 := 0.0
		maxSigma := 0.0
		eps := float64(math.Nextafter32(1, 2) - 1)
		for i := 0; i < 256; i++ {
			pi := float64(hist[i]) * scale
			mu1 *= q1
			q1 += pi
			q2 := 1 - q1
			if math.Min(q1, q2) < eps || math.Max(q1, q2) > 1-eps {
				continue
			}
			mu1 = (mu1 + float64(i)*pi) / q1
			mu2 := (mu - q1*mu1) / q2
			sigma := q1 * q2 * (mu1 - mu2) * (mu1 - mu2)
			if sigma > maxSigma {
				maxSigma = sigma
				thr = i
			}
		}
	}
	out := &grayImg{w: src.w, h: src.h, pix: make([]uint8, len(src.pix))}
	for i, p := range src.pix {
		if int(p) > thr {
			out.pix[i] = 0
		} else {
			out.pix[i] = 255
		}
	}
	return out
}

var gauss31 = gaussianKernel(31)

func gaussianKernel(n int) []float32 {
	sigma := 0.3*(float64(n-1)*0.5-1) + 0.8
	k := make([]float64, n)
	mid := float64(n-1) / 2
	inv := -0.5 / (sigma * sigma)
	var sum float64
	for i := 0; i < n; i++ {
		x := float64(i) - mid
		k[i] = math.Exp(inv * x * x)
		sum += k[i]
	}
	out := make([]float32, n)
	for i := range k {
		out[i] = float32(k[i] / sum)
	}
	return out
}

func gaussianBlurReplicate(src *grayImg, k []float32) []float32 {
	h, w := src.h, src.w
	if h == 0 || w == 0 {
		return nil
	}
	r := len(k) / 2
	tmp := make([]float32, w*h)
	pad := make([]float32, w+2*r)
	for y := 0; y < h; y++ {
		row := src.pix[y*w : y*w+w]
		for i := 0; i < r; i++ {
			pad[i] = float32(row[0])
		}
		for x := 0; x < w; x++ {
			pad[r+x] = float32(row[x])
		}
		last := float32(row[w-1])
		for i := 0; i < r; i++ {
			pad[r+w+i] = last
		}
		for x := 0; x < w; x++ {
			var s float64
			for i := range k {
				s += float64(k[i]) * float64(pad[x+i])
			}
			tmp[y*w+x] = float32(s)
		}
	}
	out := make([]float32, w*h)
	vpad := make([]float32, h+2*r)
	for x := 0; x < w; x++ {
		for i := 0; i < r; i++ {
			vpad[i] = tmp[x]
		}
		for y := 0; y < h; y++ {
			vpad[r+y] = tmp[y*w+x]
		}
		last := tmp[(h-1)*w+x]
		for i := 0; i < r; i++ {
			vpad[r+h+i] = last
		}
		for y := 0; y < h; y++ {
			var s float64
			for i := range k {
				s += float64(k[i]) * float64(vpad[y+i])
			}
			out[y*w+x] = float32(s)
		}
	}
	return out
}

func adaptiveInvGaussian(src *grayImg) *grayImg {
	blur := gaussianBlurReplicate(src, gauss31)
	out := &grayImg{w: src.w, h: src.h, pix: make([]uint8, len(src.pix))}
	for i, p := range src.pix {
		mean := roundToEven(float64(blur[i]))
		if mean < 0 {
			mean = 0
		}
		if mean > 255 {
			mean = 255
		}
		if int(p) <= mean-15 {
			out.pix[i] = 255
		}
	}
	return out
}

type ccStat struct {
	x, y, w, h int
	area       int
	cx, cy     float64
	label      int
}

func connectedComponents(bin *grayImg) (labels []int, stats []ccStat) {
	w, h := bin.w, bin.h
	parent := []int{0}
	find := func(a int) int {
		for parent[a] != a {
			parent[a] = parent[parent[a]]
			a = parent[a]
		}
		return a
	}
	union := func(a, b int) int {
		ra, rb := find(a), find(b)
		if ra == rb {
			return ra
		}
		if ra < rb {
			parent[rb] = ra
			return ra
		}
		parent[ra] = rb
		return rb
	}
	labels = make([]int, w*h)
	next := 1
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if bin.pix[y*w+x] == 0 {
				continue
			}
			var neigh []int
			if x > 0 && labels[y*w+x-1] != 0 {
				neigh = append(neigh, labels[y*w+x-1])
			}
			if y > 0 {
				if labels[(y-1)*w+x] != 0 {
					neigh = append(neigh, labels[(y-1)*w+x])
				}
				if x > 0 && labels[(y-1)*w+x-1] != 0 {
					neigh = append(neigh, labels[(y-1)*w+x-1])
				}
				if x+1 < w && labels[(y-1)*w+x+1] != 0 {
					neigh = append(neigh, labels[(y-1)*w+x+1])
				}
			}
			if len(neigh) == 0 {
				labels[y*w+x] = next
				parent = append(parent, next)
				next++
				continue
			}
			r := find(neigh[0])
			for _, n := range neigh[1:] {
				r = union(r, find(n))
			}
			labels[y*w+x] = r
		}
	}
	for i, lab := range labels {
		if lab != 0 {
			labels[i] = find(lab)
		}
	}
	type acc struct {
		minX, minY, maxX, maxY int
		area                   int
		sx, sy                 int64
		seen                   bool
	}
	order := []int{}
	accs := map[int]*acc{}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			lab := labels[y*w+x]
			if lab == 0 {
				continue
			}
			a := accs[lab]
			if a == nil {
				a = &acc{minX: x, minY: y, maxX: x, maxY: y}
				accs[lab] = a
				order = append(order, lab)
			}
			a.area++
			if x < a.minX {
				a.minX = x
			}
			if y < a.minY {
				a.minY = y
			}
			if x > a.maxX {
				a.maxX = x
			}
			if y > a.maxY {
				a.maxY = y
			}
			a.sx += int64(x)
			a.sy += int64(y)
		}
	}
	remap := map[int]int{}
	for i, lab := range order {
		remap[lab] = i + 1
		a := accs[lab]
		stats = append(stats, ccStat{
			x: a.minX, y: a.minY,
			w: a.maxX - a.minX + 1, h: a.maxY - a.minY + 1,
			area:  a.area,
			cx:    float64(a.sx) / float64(a.area),
			cy:    float64(a.sy) / float64(a.area),
			label: i + 1,
		})
	}
	for i, lab := range labels {
		if lab != 0 {
			labels[i] = remap[lab]
		}
	}
	return labels, stats
}

func fft1(a []complex128, invert bool) {
	n := len(a)
	j := 0
	for i := 1; i < n; i++ {
		bit := n >> 1
		for ; j&bit != 0; bit >>= 1 {
			j ^= bit
		}
		j ^= bit
		if i < j {
			a[i], a[j] = a[j], a[i]
		}
	}
	for length := 2; length <= n; length <<= 1 {
		ang := 2 * math.Pi / float64(length)
		if invert {
			ang = -ang
		}
		wlen := complex(math.Cos(ang), math.Sin(ang))
		half := length >> 1
		for i := 0; i < n; i += length {
			w := complex(1, 0)
			for k := 0; k < half; k++ {
				u := a[i+k]
				v := a[i+k+half] * w
				a[i+k] = u + v
				a[i+k+half] = u - v
				w *= wlen
			}
		}
	}
	if invert {
		inv := 1 / float64(n)
		for i := range a {
			a[i] *= complex(inv, 0)
		}
	}
}
