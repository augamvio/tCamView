package main

import "testing"

func TestPrimaryKeepsSavedPosition(t *testing.T) {
	x, y := cascadeWindowLocation(170, 120, 660, 510, 0, 0, 1920, 1040, 0)
	if x != 170 || y != 120 {
		t.Fatalf("primary moved: %d,%d", x, y)
	}
}
func TestSecondaryWindowsCascade(t *testing.T) {
	for slot := 1; slot <= 3; slot++ {
		x, y := cascadeWindowLocation(170, 120, 660, 510, 0, 0, 1920, 1040, slot)
		want := int32(170 + 40*slot)
		if x != want || y != int32(120+40*slot) {
			t.Fatalf("slot %d: %d,%d", slot, x, y)
		}
	}
}
func TestCascadeFitsWorkArea(t *testing.T) {
	x, y := cascadeWindowLocation(1350, 740, 540, 280, 0, 0, 1920, 1040, 2)
	if x < 0 || y < 0 || x+540 > 1920 || y+280 > 1040 {
		t.Fatalf("offscreen: %d,%d", x, y)
	}
}
func TestCascadeNegativeMonitorCoordinates(t *testing.T) {
	x, y := cascadeWindowLocation(-1600, 120, 640, 480, -1920, 0, 0, 1040, 1)
	if x < -1920 || x+640 > 0 || y < 0 || y+480 > 1040 {
		t.Fatalf("offscreen: %d,%d", x, y)
	}
}
