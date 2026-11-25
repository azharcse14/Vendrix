package shop

import (
	"maps"
	"math"
	"testing"
)

// TestContrastWarnings (9.3, v1.12): `packages/shared/test/theme/tokens_test.dart` er vector; ratio gulo Dart er
// `contrastWarnings` theke (duita ek rokom na hole admin preview ar draft save alada bolbe).
func TestContrastWarnings(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want float64
		tol  float64
	}{
		{"#000000", "#FFFFFF", 21, 0.001},
		{"#FFFFFF", "#000000", 21, 0.001},
		{"#777777", "#FFFFFF", 4.48, 0.01},
		{"#1F5A32", "#1F5A32", 1, 0.001},
	} {
		if r := contrastRatio(c.a, c.b); math.Abs(r-c.want) > c.tol {
			t.Errorf("ratio %s %s = %v, chai %v", c.a, c.b, r, c.want)
		}
	}
	if got := mixColor("#000000", "#FFFFFF", 0.5); got != "#808080" {
		t.Errorf("mix: %s", got)
	}
	if got := mixColor("#FBFBF6", "#FFFFFF", 0.5); got != "#FDFDFB" {
		t.Errorf("surface: %s", got)
	}

	for name, p := range presets {
		if w := ContrastWarnings(p.colors); len(w) != 0 {
			t.Errorf("%s: %+v", name, w)
		}
	}

	with := func(preset string, change map[string]string) map[string]string {
		m := maps.Clone(presets[preset].colors)
		maps.Copy(m, change)
		return m
	}
	type w struct {
		fg, bg string
		ratio  float64
	}
	for name, c := range map[string]struct {
		colors map[string]string
		want   []w
	}{
		"bad": {with("fashion", map[string]string{"text": "#BBBBBB", "primary": "#F0F0F0"}), []w{
			{"text", "background", 1.9197964092167106},
			{"text", "surface", 1.9197964092167106},
			{"text", "tint", 1.6476724154232874},
			{"on-primary", "primary", 1.6846069400078056},
			{"primary", "background", 1.139610887040401},
		}},
		"halka primary": {with("organic", map[string]string{"primary": "#A8D5B5"}), []w{{"primary", "background", 1.5744460195970367}}},
		"rongin pichon": {with("organic", map[string]string{"background": "#C9A5A5"}), []w{{"primary", "background", 3.665627541612173}}},
		"choto haat": {with("organic", map[string]string{"accent": "#808080", "text": "#777777"}), []w{
			{"text", "background", 4.314208911593781},
			{"text", "surface", 4.396982330220749},
			{"text", "tint", 3.7182264834442447},
			{"on-accent", "accent", 3.9494396480491156},
		}},
	} {
		got := ContrastWarnings(c.colors)
		if len(got) != len(c.want) {
			t.Errorf("%s: %+v", name, got)
			continue
		}
		for i, g := range got {
			e := c.want[i]
			if g.Code != "theme.low_contrast" || g.Foreground != e.fg || g.Background != e.bg || math.Abs(g.Ratio-e.ratio) > 1e-9 {
				t.Errorf("%s[%d]: %+v, chai %+v", name, i, g, e)
			}
		}
	}
}
