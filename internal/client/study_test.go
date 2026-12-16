package client

import "testing"

func TestStudySecondsForSinglePage(t *testing.T) {
	if got := studySecondsFor(itemInfo{singlePageStudy: true}, 20, 7); got != 127 {
		t.Fatalf("single page course = %v, want 127", got)
	}
	if got := studySecondsFor(itemInfo{singlePageStudy: true}, 200, 7); got != 207 {
		t.Fatalf("single page course with longer base = %v, want 207", got)
	}
	if got := studySecondsFor(itemInfo{}, 20, 7); got != 27 {
		t.Fatalf("normal course = %v, want 27", got)
	}
	if got := studySecondsFor(itemInfo{singlePageStudy: true, usesApinext: true}, 20, 7); got != 27 {
		t.Fatalf("apinext course = %v, want 27", got)
	}
}
