package captcha

import (
	"bytes"
	"embed"
	"encoding/binary"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"math"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"

	"github.com/hangone/WeBan/internal/logx"
)

const charset = "0123456789abcdefghijklmnopqrstuvwxyz"

//go:embed weights/*.f32
var weightFS embed.FS

func init() {
	loadWeights()
}

type convW struct {
	weight []float32
	bias   []float32
	in     int
	out    int
}

type netWeights struct {
	c1, c2, c3, c4, c5 convW
	fc1W, fc1B         []float32
	fc2W, fc2B         []float32
}

var weights netWeights

func loadF32(name string) []float32 {
	b, err := weightFS.ReadFile("weights/" + name)
	if err != nil {
		panic(err)
	}
	if len(b)%4 != 0 {
		panic("bad weight " + name)
	}
	out := make([]float32, len(b)/4)
	for i := range out {
		out[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[i*4 : i*4+4]))
	}
	return out
}

func loadWeights() {
	weights.c1 = convW{weight: loadF32("features_0_weight.f32"), bias: loadF32("features_0_bias.f32"), in: 1, out: 32}
	weights.c2 = convW{weight: loadF32("features_2_weight.f32"), bias: loadF32("features_2_bias.f32"), in: 32, out: 32}
	weights.c3 = convW{weight: loadF32("features_6_weight.f32"), bias: loadF32("features_6_bias.f32"), in: 32, out: 64}
	weights.c4 = convW{weight: loadF32("features_8_weight.f32"), bias: loadF32("features_8_bias.f32"), in: 64, out: 64}
	weights.c5 = convW{weight: loadF32("features_12_weight.f32"), bias: loadF32("features_12_bias.f32"), in: 64, out: 128}
	weights.fc1W = loadF32("fc_0_weight.f32")
	weights.fc1B = loadF32("fc_0_bias.f32")
	weights.fc2W = loadF32("fc_3_weight.f32")
	weights.fc2B = loadF32("fc_3_bias.f32")
}

// Recognize 识别 4 位登录验证码。失败返回空字符串。
func Recognize(imageBytes []byte, log *logx.Logger) string {
	img, err := decodeImage(imageBytes)
	if err != nil || img == nil {
		return ""
	}
	code, err := recognizeImage(img)
	if err != nil {
		if log != nil {
			log.Errorf("验证码识别异常: %v", err)
		}
		return ""
	}
	if log != nil {
		log.Infof("自动验证码识别结果: %s", code)
	}
	if len(code) == 4 {
		return code
	}
	if log != nil {
		log.Warning("验证码识别结果长度不正确，正在重试")
	}
	return ""
}

func decodeImage(b []byte) (image.Image, error) {
	if len(b) == 0 {
		return nil, errEmptyImage
	}
	img, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	return img, nil
}

var errEmptyImage = errString("空图像")

type errString string

func (e errString) Error() string { return string(e) }

func recognizeImage(img image.Image) (string, error) {
	g := toGray(img)
	if g.w == 0 || g.h == 0 {
		return "", errEmptyImage
	}
	seg := g.w / 4
	var buf [4]byte
	for i := 0; i < 4; i++ {
		x0 := i * seg
		x1 := x0 + seg
		if i == 3 {
			x1 = g.w
		}
		if x1 <= x0 {
			return "", errEmptyImage
		}
		ch := cropGray(g, x0, 0, x1-x0, g.h)
		small := resizeBilinear(ch, 28, 28)
		in := make([]float32, 28*28)
		for j, p := range small.pix {
			in[j] = float32(p) / 255
		}
		out := infer(in)
		buf[i] = charset[argmax(out)]
	}
	return string(buf[:]), nil
}

func argmax(v []float32) int {
	best := 0
	for i := 1; i < len(v); i++ {
		if v[i] > v[best] {
			best = i
		}
	}
	return best
}

func infer(in []float32) []float32 {
	x, _, _ := convReLU(in, 28, 28, weights.c1)
	x, _, _ = convReLU(x, 28, 28, weights.c2)
	x, h, w := maxPool2(x, 28, 28, weights.c2.out)
	x, _, _ = convReLU(x, h, w, weights.c3)
	x, _, _ = convReLU(x, h, w, weights.c4)
	x, h, w = maxPool2(x, h, w, weights.c4.out)
	x, h, w = convReLU(x, h, w, weights.c5)
	gap := globalAvg(x, h, w, weights.c5.out)
	hid := gemm(gap, weights.fc1W, weights.fc1B, 64)
	relu(hid)
	return gemm(hid, weights.fc2W, weights.fc2B, 36)
}

func convReLU(in []float32, h, w int, layer convW) ([]float32, int, int) {
	out := conv3(in, h, w, layer)
	relu(out)
	return out, h, w
}

func conv3(in []float32, h, w int, layer convW) []float32 {
	cout := layer.out
	cin := layer.in
	out := make([]float32, cout*h*w)
	for oc := 0; oc < cout; oc++ {
		bias := float32(0)
		if oc < len(layer.bias) {
			bias = layer.bias[oc]
		}
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				sum := bias
				for ic := 0; ic < cin; ic++ {
					for ky := 0; ky < 3; ky++ {
						iy := y + ky - 1
						if iy < 0 || iy >= h {
							continue
						}
						for kx := 0; kx < 3; kx++ {
							ix := x + kx - 1
							if ix < 0 || ix >= w {
								continue
							}
							wv := layer.weight[((oc*cin+ic)*3+ky)*3+kx]
							sum += in[(ic*h+iy)*w+ix] * wv
						}
					}
				}
				out[(oc*h+y)*w+x] = sum
			}
		}
	}
	return out
}

func relu(v []float32) {
	for i, x := range v {
		if x < 0 {
			v[i] = 0
		}
	}
}

func maxPool2(in []float32, h, w, c int) ([]float32, int, int) {
	oh, ow := h/2, w/2
	out := make([]float32, c*oh*ow)
	for ic := 0; ic < c; ic++ {
		for y := 0; y < oh; y++ {
			for x := 0; x < ow; x++ {
				m := float32(math.Inf(-1))
				base := ic * h * w
				for ky := 0; ky < 2; ky++ {
					for kx := 0; kx < 2; kx++ {
						v := in[base+(y*2+ky)*w+(x*2+kx)]
						if v > m {
							m = v
						}
					}
				}
				out[(ic*oh+y)*ow+x] = m
			}
		}
	}
	return out, oh, ow
}

func globalAvg(in []float32, h, w, c int) []float32 {
	out := make([]float32, c)
	n := float32(h * w)
	for ic := 0; ic < c; ic++ {
		var s float32
		base := ic * h * w
		for i := 0; i < h*w; i++ {
			s += in[base+i]
		}
		out[ic] = s / n
	}
	return out
}

func gemm(in, weight, bias []float32, nOut int) []float32 {
	nIn := len(in)
	out := make([]float32, nOut)
	for i := 0; i < nOut; i++ {
		s := bias[i]
		row := weight[i*nIn : (i+1)*nIn]
		for j := 0; j < nIn; j++ {
			s += in[j] * row[j]
		}
		out[i] = s
	}
	return out
}

func resizeBilinear(src *grayImg, w, h int) *grayImg {
	dst := image.NewGray(image.Rect(0, 0, w, h))
	srcImg := image.NewGray(image.Rect(0, 0, src.w, src.h))
	copy(srcImg.Pix, src.pix)
	draw.BiLinear.Scale(dst, dst.Bounds(), srcImg, srcImg.Bounds(), draw.Src, nil)
	return &grayImg{w: w, h: h, pix: append([]uint8(nil), dst.Pix...)}
}

func toGray(img image.Image) *grayImg {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	g := &grayImg{w: w, h: h, pix: make([]uint8, w*h)}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			r, gg, bb, _ := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
			g.pix[y*w+x] = bgrToGray(uint8(r>>8), uint8(gg>>8), uint8(bb>>8))
		}
	}
	return g
}

func bgrToGray(r, g, b uint8) uint8 {
	// OpenCV 4.10 COLOR_BGR2GRAY 的 8 位整数式。
	y := (9798*int(r) + 19235*int(g) + 3735*int(b) + 16384) >> 15
	if y > 255 {
		return 255
	}
	if y < 0 {
		return 0
	}
	return uint8(y)
}
