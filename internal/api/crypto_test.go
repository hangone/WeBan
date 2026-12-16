package api

import (
	"bytes"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestLoginAndApinextCipher(t *testing.T) {
	loginPlain := `{"keyNumber":"2021001","password":"p@ss","tenantCode":"0000010","time":1710000000123,"verifyCode":"ab12"}`
	if got := orderedJSON([]kv{
		{"keyNumber", "2021001"},
		{"password", "p@ss"},
		{"tenantCode", "0000010"},
		{"time", int64(1710000000123)},
		{"verifyCode", "ab12"},
	}); got != loginPlain {
		t.Fatalf("login json\ngot  %s\nwant %s", got, loginPlain)
	}
	const loginWant = "CqD6fkgBsuGO56GUzrNAu1uvDKSH2auvMV4MRksU5R4yUX2f7HP3ghN4rk8d1sjhRvh27Qz4z9lH2dyiPElzuPjESj82g7GZn1uhjJHCPNdy2cgnpge6WI8Lpvs4e02CFed08J8-wYSXFv4eRQ9-Gg=="
	if got := encryptLogin([]byte(loginPlain)); got != loginWant {
		t.Fatalf("login cipher\ngot  %s\nwant %s", got, loginWant)
	}

	apiPlain := `{"userCourseId":"uc-1","uniqueNo":"6f1e2d3c-4b5a-6978-8d9e-0a1b2c3d4e5f","userId":"uid","courseId":"cid","userProjectId":"up","finished":2,"step":3,"nonstr":"abc","tenantCode":"0000010"}`
	if got := orderedJSON([]kv{
		{"userCourseId", "uc-1"},
		{"uniqueNo", "6f1e2d3c-4b5a-6978-8d9e-0a1b2c3d4e5f"},
		{"userId", "uid"},
		{"courseId", "cid"},
		{"userProjectId", "up"},
		{"finished", 2},
		{"step", 3},
		{"nonstr", "abc"},
		{"tenantCode", "0000010"},
	}); got != apiPlain {
		t.Fatalf("apinext json\ngot  %s\nwant %s", got, apiPlain)
	}
	const apiWant = "U0NXcDRYcGZwQ3F0a2MwOW9IUzg3QkhFcDRSNGF1R0JoWElEellPQnhKUzhYa2Irbllyazc0c3hpT3VPVDZGT09aVE82eUxzTGpRNVgwamJOQVFXazBScDlvek0yZkZxci9aSHZTMTMrZjUvK0JWcmRRQzRHc2M3L3NpVHpSNlNJMERUUkkreW9nVlVpYjQxVnQ4OGM5TUYvMk5wR2t2VnN0RElCOW93czVIMXg0V01XRFhxSVRkSHA3MFJwWWZLQjFJVFQ4cVBZUkw4QnhxUS8wT2VjN09IV2EyQ0lnOHdSMXJ3bjY4SElkMTFaeXhWVVJwNGpHSjFOVVVURHhjVg=="
	if got := encryptApinext([]byte(apiPlain)); got != apiWant {
		t.Fatalf("apinext cipher\ngot  %s\nwant %s", got, apiWant)
	}
}

func TestSignSHA1Vectors(t *testing.T) {
	tests := []struct {
		name   string
		secret string
		fields []kv
		want   string
	}{
		{
			name:   "pharos service",
			secret: "75uet0kwvnc90xo",
			fields: []kv{
				{"appKey", "00000001"},
				{"format", "json"},
				{"v", "1.0"},
				{"timestamp", "1710000000.5"},
				{"clientId", "pharos"},
				{"service", "mercury.microlecture.listQuestion"},
				{"id", "A10001"},
				{"empty", ""},
				{"flag", true},
				{"off", false},
				{"zero", 0},
			},
			want: "D242F800B95979D19A68CB9268E772389886818E",
		},
		{
			name:   "operation service",
			secret: "52c203760cf28798a44f6ac4",
			fields: []kv{
				{"tenantCode", "73000001"},
				{"userId", "u1"},
				{"currentUserId", "u1"},
				{"targetId", "c1"},
				{"service", "/comment/comment/getDetail.api"},
				{"clientId", "operation"},
				{"empty", ""},
				{"flag", true},
			},
			want: "00A6671896F4367BAB84B2E3A1AE5F5A448C84F9",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := signSHA1(tt.secret, tt.fields); got != tt.want {
				t.Fatalf("signSHA1() = %s, want %s", got, tt.want)
			}
		})
	}
}

func TestUTF16To8(t *testing.T) {
	want := []byte{0xe4, 0xb8, 0xad, 0xed, 0xa0, 0xbd, 0xed, 0xb8, 0x80}
	if got := utf16to8("中😀"); !bytes.Equal(got, want) {
		t.Fatalf("utf16to8() = % x, want % x", got, want)
	}
}

func TestFormScalarBool(t *testing.T) {
	if got := formScalar(true); got != "true" {
		t.Fatalf("formScalar(true) = %q, want %q", got, "true")
	}
	if got := formScalar(false); got != "false" {
		t.Fatalf("formScalar(false) = %q, want %q", got, "false")
	}
}

func TestTimestampFormat(t *testing.T) {
	withFraction := regexp.MustCompile(`^[0-9]{10}(\.[0-9]{0,2}[1-9])?$`)
	secondsOnly := regexp.MustCompile(`^[0-9]{10}$`)
	for i := 0; i < 50; i++ {
		before := time.Now().Unix()
		got := timestamp(10, 3)
		after := time.Now().Unix()
		if !withFraction.MatchString(got) {
			t.Fatalf("timestamp(10, 3) = %q, want 10 digits with optional trimmed fraction", got)
		}
		if strings.HasSuffix(got, ".0") {
			t.Fatalf("timestamp(10, 3) = %q, want no trailing fractional zero", got)
		}
		head := strings.SplitN(got, ".", 2)[0]
		sec, err := strconv.ParseInt(head, 10, 64)
		if err != nil || sec < before || sec > after {
			t.Fatalf("timestamp(10, 3) = %q, seconds %d outside [%d, %d]", got, sec, before, after)
		}
	}
	if got := timestamp(10, 0); !secondsOnly.MatchString(got) {
		t.Fatalf("timestamp(10, 0) = %q, want 10 digits", got)
	}
}
