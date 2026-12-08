package api

import "testing"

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
