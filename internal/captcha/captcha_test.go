package captcha

import (
	"bytes"
	"image"
	"image/png"
	"math"
	"strings"
	"testing"
	"time"
)

func TestRecognizeEmpty(t *testing.T) {
	if got := Recognize(nil, nil); got != "" {
		t.Fatalf("nil image -> %q", got)
	}
	if got := Recognize([]byte("not-an-image"), nil); got != "" {
		t.Fatalf("bad image -> %q", got)
	}
}

func TestRecognizeEmbeddedModelOffline(t *testing.T) {
	glyphs := [4][7]string{
		{"00100", "01100", "00100", "00100", "00100", "00100", "01110"},
		{"01110", "10001", "00001", "00010", "00100", "01000", "11111"},
		{"11110", "00001", "00001", "01110", "00001", "00001", "11110"},
		{"00010", "00110", "01010", "10010", "11111", "00010", "00010"},
	}
	img := image.NewGray(image.Rect(0, 0, 112, 28))
	for i := range img.Pix {
		img.Pix[i] = 255
	}
	for character, glyph := range glyphs {
		for row, pixels := range glyph {
			for col, pixel := range pixels {
				if pixel != '1' {
					continue
				}
				for dy := range 3 {
					for dx := range 3 {
						img.Pix[(row*3+dy+3)*img.Stride+character*28+col*3+dx+6] = 0
					}
				}
			}
		}
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, img); err != nil {
		t.Fatal(err)
	}
	code := Recognize(encoded.Bytes(), nil)
	if len(code) != 4 || strings.Trim(code, charset) != "" {
		t.Fatalf("embedded model returned invalid login code %q", code)
	}
}

func TestDetectBrowserNoPanic(t *testing.T) {
	_ = DetectBrowser()
	_ = IsNonInteractive()
}

func TestDetectPointsNilAndZero(t *testing.T) {
	pts, cands, _ := DetectPoints(nil, nil)
	if cands != nil {
		t.Fatalf("cands %#v", cands)
	}
	for _, p := range pts {
		if p != nil {
			t.Fatal("point")
		}
	}
	a := image.NewGray(image.Rect(0, 0, 48, 36))
	b := image.NewGray(image.Rect(0, 0, 64, 48))
	pts, _, _ = DetectPoints(a, b)
	for _, p := range pts {
		if p != nil {
			t.Fatal("zero image point")
		}
	}
}

func TestNearestAndGrayAndOtsu(t *testing.T) {
	if nearestIndex(17, 100, 34) != 49 {
		t.Fatalf("nearest %d", nearestIndex(17, 100, 34))
	}
	if bgrToGray(30, 20, 10) != 22 {
		t.Fatalf("gray %d", bgrToGray(30, 20, 10))
	}
	pix := []uint8{
		0, 0, 10, 10, 200, 200,
		0, 0, 10, 10, 200, 200,
		5, 5, 12, 12, 180, 180,
		5, 5, 12, 12, 180, 180,
	}
	out := otsuInv(&grayImg{w: 6, h: 4, pix: pix})
	if out.pix[2] != 255 || out.pix[4] != 0 || out.pix[14] != 255 {
		t.Fatalf("%v", out.pix)
	}
}

func TestMatchFFTMatchesDirect(t *testing.T) {
	iw, ih := 24, 20
	tw, th := 6, 5
	img := make([]uint8, iw*ih)
	tpl := make([]uint8, tw*th)
	for i := range img {
		img[i] = uint8((i*37 + 11) % 251)
	}
	for i := range tpl {
		tpl[i] = uint8((i*19 + 3) % 200)
	}
	for y := 0; y < th; y++ {
		for x := 0; x < tw; x++ {
			img[(2+y)*iw+(3+x)] = tpl[y*tw+x]
		}
	}
	n := float64(tw * th)
	var sumT, sumT2 float64
	for _, v := range tpl {
		fv := float64(v)
		sumT += fv
		sumT2 += fv * fv
	}
	sumT2c := sumT2 - sumT*sumT/n
	ds, dx, dy, ok1 := matchDirect(img, tpl, iw, ih, tw, th, sumT, sumT2c, n)
	fs, fx, fy, ok2 := matchFFT(img, tpl, iw, ih, tw, th, sumT, sumT2c, n)
	if !ok1 || !ok2 || dx != fx || dy != fy {
		t.Fatalf("direct (%d,%d) %g fft (%d,%d) %g", dx, dy, ds, fx, fy, fs)
	}
	if dx != 3 || dy != 2 {
		t.Fatalf("loc (%d,%d) score %g", dx, dy, ds)
	}
}

func fillRect(img *grayImg, x, y, w, h int) {
	for yy := y; yy < y+h && yy < img.h; yy++ {
		if yy < 0 {
			continue
		}
		for xx := x; xx < x+w && xx < img.w; xx++ {
			if xx >= 0 {
				img.pix[yy*img.w+xx] = 255
			}
		}
	}
}

func fillDisk(img *grayImg, cx, cy, r int) {
	for y := cy - r; y <= cy+r; y++ {
		for x := cx - r; x <= cx+r; x++ {
			if x < 0 || y < 0 || x >= img.w || y >= img.h {
				continue
			}
			dx, dy := x-cx, y-cy
			if dx*dx+dy*dy <= r*r {
				img.pix[y*img.w+x] = 255
			}
		}
	}
}

func fillL(img *grayImg, x, y, w, h, t int) {
	fillRect(img, x, y, w, t)
	fillRect(img, x, y, t, h)
}

func TestLocateWithTemplateCenter(t *testing.T) {
	main := &grayImg{w: 220, h: 180, pix: make([]uint8, 220*180)}
	fillL(main, 80, 50, 48, 36, 12)
	fillDisk(main, 36, 36, 16)
	query := &grayImg{w: 40, h: 32, pix: make([]uint8, 40*32)}
	fillL(query, 4, 4, 24, 18, 6)
	score, center := locateWithTemplate(query, main)
	if center == nil || score < 0.70 {
		t.Fatalf("score %g center %v", score, center)
	}
	if math.Hypot(float64(center.x-104), float64(center.y-68)) > 12 {
		t.Fatalf("center (%d,%d) score %g", center.x, center.y, score)
	}
}

func TestScoreCandidatesPrefersL(t *testing.T) {
	main := &grayImg{w: 220, h: 180, pix: make([]uint8, 220*180)}
	fillL(main, 80, 50, 48, 36, 12)
	fillDisk(main, 36, 36, 16)
	query := &grayImg{w: 40, h: 32, pix: make([]uint8, 40*32)}
	fillL(query, 4, 4, 24, 18, 6)
	cands := []mainCand{
		{cx: 104, cy: 68, x: 80, y: 50, w: 48, h: 36},
		{cx: 36, cy: 36, x: 20, y: 20, w: 32, h: 32},
	}
	scores := scoreCandidates(query, main, cands, nil)
	if scores[0] < 0.70 || scores[0] <= scores[1] {
		t.Fatalf("scores %v", scores)
	}
}

func fillBar(m *grayImg, x, y, w, h int) {
	for yy := y; yy < y+h && yy < m.h; yy++ {
		for xx := x; xx < x+w && xx < m.w; xx++ {
			if xx >= 0 && yy >= 0 {
				m.pix[yy*m.w+xx] = 255
			}
		}
	}
}

func TestAssignDoesNotSteal(t *testing.T) {
	blank := func() *grayImg {
		return &grayImg{w: 48, h: 48, pix: make([]uint8, 48*48)}
	}
	exact := blank()
	fillBar(exact, 22, 6, 4, 32)
	fillBar(exact, 14, 38, 20, 4)
	almost := blank()
	fillBar(almost, 22, 6, 4, 32)
	other := blank()
	for i := 0; i < 28; i++ {
		other.pix[(10+i%4)*48+(8+i)] = 255
	}
	var templates [3]*grayImg
	templates[0] = almost
	templates[1] = exact
	cands := []mainCand{{norm: exact}, {norm: other}}
	var base [3]float64
	picked := assignByCost(templates, cands, &base)
	if picked[0] == picked[1] || picked[1] != 0 {
		t.Fatalf("picked %v base %.2f/%.2f/%.2f", picked, base[0], base[1], base[2])
	}
}

func TestLocateUnderOneSecond(t *testing.T) {
	main := &grayImg{w: 680, h: 390, pix: make([]uint8, 680*390)}
	for i := range main.pix {
		if i%17 == 0 {
			main.pix[i] = 255
		}
	}
	fillL(main, 400, 180, 48, 36, 12)
	query := &grayImg{w: 40, h: 32, pix: make([]uint8, 40*32)}
	fillL(query, 4, 4, 24, 18, 6)
	start := time.Now()
	score, center := locateWithTemplate(query, main)
	elapsed := time.Since(start)
	if center == nil || score < 0.70 {
		t.Fatalf("score %g center %v elapsed %s", score, center, elapsed)
	}
	if elapsed > time.Second {
		t.Fatalf("locate %s", elapsed)
	}
}
