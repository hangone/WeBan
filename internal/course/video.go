package course

import (
	"math"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/dlclark/regexp2"
)

var (
	extinfRE  = mustCompile(`#EXTINF:\s*([0-9]+(?:\.[0-9]+)?)`, regexp2.None)
	variantRE = mustCompile(`#EXT-X-STREAM-INF:[^\n]*\n\s*(\S+)`, regexp2.None)
)

func FetchVideoDuration(f Fetcher, videoURL string) float64 {
	d, err := fetchVideoDuration(f, videoURL)
	if err != nil {
		return 0
	}
	return d
}

func fetchVideoDuration(f Fetcher, videoURL string) (float64, error) {
	if m3u8Path(videoURL) {
		return m3u8Duration(f, videoURL)
	}
	return mp4Duration(f, videoURL)
}

func m3u8Path(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	return strings.HasSuffix(u.Path, ".m3u8")
}

func urlJoin(base, ref string) string {
	b, err := url.Parse(base)
	if err != nil {
		return ref
	}
	r, err := url.Parse(ref)
	if err != nil {
		return ref
	}
	return b.ResolveReference(r).String()
}

func m3u8Duration(f Fetcher, videoURL string) (float64, error) {
	status, body, err := f.Get(Request{URL: videoURL, Timeout: 10 * time.Second})
	if err != nil {
		return 0, err
	}
	text := ""
	var segs []*regexp2.Match
	if status == 200 {
		text = string(body)
		segs = findAll(extinfRE, []rune(text))
		if len(segs) == 0 {
			if v := search(variantRE, []rune(text)); v != nil {
				status, body, err = f.Get(Request{URL: urlJoin(videoURL, group1(v)), Timeout: 10 * time.Second})
				if err != nil {
					return 0, err
				}
				if status == 200 {
					segs = findAll(extinfRE, []rune(string(body)))
				} else {
					segs = nil
				}
			}
		}
	}
	var sum float64
	for _, m := range segs {
		n, err := strconv.ParseFloat(group1(m), 64)
		if err != nil {
			return 0, err
		}
		sum += n
	}
	return sum, nil
}

func mp4Duration(f Fetcher, videoURL string) (float64, error) {
	var videoDuration float64
	offset := 0
	movieEnd := 0
	inMovie := false
	var full []byte
	for range 128 {
		var buf []byte
		if full == nil {
			status, body, err := f.Get(Request{
				URL:     videoURL,
				Header:  map[string]string{"Range": "bytes=" + itoa(offset) + "-" + itoa(offset+63)},
				Timeout: 10 * time.Second,
			})
			if err != nil {
				return 0, err
			}
			if status != 200 && status != 206 {
				break
			}
			if status == 200 {
				full = body
				buf = byteSlice(full, offset, offset+64)
			} else {
				buf = body
			}
		} else {
			buf = byteSlice(full, offset, offset+64)
		}
		if len(buf) < 8 {
			break
		}
		size := be(buf[:4])
		kind := buf[4:8]
		header := 8
		if size == 1 {
			header = 16
			size = be(byteSlice(buf, 8, 16))
		}
		if size < uint64(header) {
			break
		}
		if string(kind) == "moov" {
			if !addOff(&movieEnd, offset, size) {
				break
			}
			inMovie = true
			offset += header
			continue
		}
		if string(kind) == "mvhd" && inMovie {
			if len(buf) <= header {
				break
			}
			version := buf[header]
			scalePos := header + 12
			if version == 1 {
				scalePos = header + 20
			}
			durationPos := scalePos + 4
			durationSize := 4
			if version == 1 {
				durationSize = 8
			}
			if (version != 0 && version != 1) || len(buf) < durationPos+durationSize {
				break
			}
			timescale := be(buf[scalePos:durationPos])
			duration := be(buf[durationPos : durationPos+durationSize])
			if timescale != 0 {
				videoDuration = float64(duration) / float64(timescale)
			}
			break
		}
		next := 0
		if !addOff(&next, offset, size) {
			break
		}
		offset = next
		if inMovie && offset >= movieEnd {
			break
		}
	}
	return videoDuration, nil
}

func addOff(dst *int, offset int, size uint64) bool {
	if size > uint64(math.MaxInt-offset) {
		return false
	}
	*dst = offset + int(size)
	return true
}

func be(b []byte) uint64 {
	var n uint64
	for _, c := range b {
		n = n<<8 | uint64(c)
	}
	return n
}

func byteSlice(b []byte, i, j int) []byte {
	if i < 0 {
		i = 0
	}
	if i > len(b) {
		return nil
	}
	if j > len(b) {
		j = len(b)
	}
	if j < i {
		j = i
	}
	return b[i:j]
}

func itoa(n int) string {
	return strconv.Itoa(n)
}
