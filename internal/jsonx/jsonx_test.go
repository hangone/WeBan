package jsonx

import "testing"

func TestCodeOK(t *testing.T) {
	tests := []struct {
		name     string
		data     map[string]any
		allow200 bool
		want     bool
	}{
		{name: "empty object", data: map[string]any{}, want: false},
		{name: "missing code", data: map[string]any{"msg": "ok"}, want: false},
		{name: "null code", data: map[string]any{"code": nil}, want: false},
		{name: "fractional code", data: map[string]any{"code": 0.5}, want: false},
		{name: "non numeric string", data: map[string]any{"code": "abc"}, want: false},
		{name: "float zero", data: map[string]any{"code": float64(0)}, want: true},
		{name: "float one", data: map[string]any{"code": float64(1)}, want: true},
		{name: "int zero", data: map[string]any{"code": 0}, want: true},
		{name: "int one", data: map[string]any{"code": 1}, want: true},
		{name: "int 200 rejected", data: map[string]any{"code": 200}, allow200: false, want: false},
		{name: "int 200 allowed", data: map[string]any{"code": 200}, allow200: true, want: true},
		{name: "float 200 rejected", data: map[string]any{"code": float64(200)}, allow200: false, want: false},
		{name: "float 200 allowed", data: map[string]any{"code": float64(200)}, allow200: true, want: true},
		{name: "string zero", data: map[string]any{"code": "0"}, want: true},
		{name: "string one", data: map[string]any{"code": "1"}, want: true},
		{name: "string 200 rejected", data: map[string]any{"code": "200"}, allow200: false, want: false},
		{name: "string 200 allowed", data: map[string]any{"code": "200"}, allow200: true, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := CodeOK(tt.data, tt.allow200); got != tt.want {
				t.Fatalf("CodeOK(%#v, %v) = %v, want %v", tt.data, tt.allow200, got, tt.want)
			}
		})
	}
}
