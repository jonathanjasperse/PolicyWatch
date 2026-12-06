package main

import "testing"

func TestFitSize(t *testing.T) {
	type size struct{ w, h, minW, minH int }
	for _, c := range []struct {
		name         string
		roomW, roomH int
		want         size
	}{
		{"unknown screen", 0, 0, size{wantWidth, wantHeight, minWidth, minHeight}},
		{"big screen", 2544, 1384, size{wantWidth, wantHeight, minWidth, minHeight}},
		// 1920 × 1200 at 150%, less the taskbar: 1280 × 769, less the margin.
		{"1920x1200 at 150%", 1264, 753, size{1264, 753, minWidth, minHeight}},
		// 1366 × 768 at 125%: 1093 × 574 less the margin.
		{"1366x768 at 125%", 1077, 558, size{1077, 558, minWidth, 558}},
		{"tiny", 700, 400, size{700, 400, 700, 400}},
	} {
		w, h, minW, minH := fitSize(c.roomW, c.roomH)
		if got := (size{w, h, minW, minH}); got != c.want {
			t.Errorf("%s: fitSize(%d, %d) = %+v, want %+v", c.name, c.roomW, c.roomH, got, c.want)
		}
	}
}
