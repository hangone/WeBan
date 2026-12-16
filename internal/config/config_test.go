package config

import "testing"

func TestMergeAINormalizesEnable(t *testing.T) {
	merged := MergeAI(map[string]any{"enable": "false"}, CLI{})
	value, ok := merged["enable"].(bool)
	if !ok || value {
		t.Fatalf("enable = %#v, want bool false", merged["enable"])
	}
	for _, raw := range []any{"true", "yes", "1", true, 1, float64(1)} {
		merged = MergeAI(map[string]any{"enable": raw}, CLI{})
		value, ok := merged["enable"].(bool)
		if !ok || !value {
			t.Fatalf("enable %#v -> %#v, want bool true", raw, merged["enable"])
		}
	}
	for _, raw := range []any{"false", "no", "0", false, 0, float64(0)} {
		merged = MergeAI(map[string]any{"enable": raw}, CLI{})
		value, ok := merged["enable"].(bool)
		if !ok || value {
			t.Fatalf("enable %#v -> %#v, want bool false", raw, merged["enable"])
		}
	}
	flag := "false"
	merged = MergeAI(map[string]any{"enable": true}, CLI{AIEnable: &flag})
	if value, ok := merged["enable"].(bool); !ok || value {
		t.Fatalf("CLI override = %#v, want false", merged["enable"])
	}
}
