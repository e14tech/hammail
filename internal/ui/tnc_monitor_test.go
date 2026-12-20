package ui

import "testing"

func TestRXLevelPercent(t *testing.T) {
	if got := rxLevelPercent(0.42); got != 42 {
		t.Fatalf("unit rx level = %d, want 42", got)
	}
	if got := rxLevelPercent(67); got != 67 {
		t.Fatalf("percent rx level = %d, want 67", got)
	}
	if got := rxLevelPercent(-3); got != 0 {
		t.Fatalf("negative rx level = %d, want 0", got)
	}
	if got := rxLevelPercent(140); got != 100 {
		t.Fatalf("high rx level = %d, want 100", got)
	}
}
