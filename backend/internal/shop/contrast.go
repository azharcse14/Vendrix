package shop

import (
	"fmt"
	"math"
	"strconv"
)

// 9.3 er hishab; `packages/shared/lib/theme/tokens.dart` er sathe hubohu (admin preview ar draft save ek kotha
// bole). Rong `#RRGGBB`: ValidateSettings er pore dako.

const minContrast = 4.5

// ContrastWarning: kom contrast er jora (token naam).
type ContrastWarning struct {
	Code       string  `json:"code"`
	Foreground string  `json:"foreground"`
	Background string  `json:"background"`
	Ratio      float64 `json:"ratio"`
}

func rgb(hex string) (c [3]float64) {
	for i := range c {
		n, _ := strconv.ParseUint(hex[1+2*i:3+2*i], 16, 8)
		c[i] = float64(n)
	}
	return c
}

// mixColor: sRGB channel e linear mix, t = 0 hole a (v1.12).
func mixColor(a, b string, t float64) string {
	x, y := rgb(a), rgb(b)
	var m [3]int
	for i := range m {
		m[i] = int(math.Round(x[i] + (y[i]-x[i])*t))
	}
	return fmt.Sprintf("#%02X%02X%02X", m[0], m[1], m[2])
}

func luminance(hex string) float64 {
	c := rgb(hex)
	for i, v := range c {
		if s := v / 255; s <= 0.04045 {
			c[i] = s / 12.92
		} else {
			c[i] = math.Pow((s+0.055)/1.055, 2.4)
		}
	}
	return 0.2126*c[0] + 0.7152*c[1] + 0.0722*c[2]
}

// contrastRatio (WCAG): 1 theke 21.
func contrastRatio(a, b string) float64 {
	x, y := luminance(a), luminance(b)
	return (max(x, y) + 0.05) / (min(x, y) + 0.05)
}

// ContrastWarnings: theme er 5 rong theke 9.3 er 6 jora; 4.5 er niche hole warning. Save atkay na.
func ContrastWarnings(colors map[string]string) []ContrastWarning {
	t := map[string]string{
		"primary": colors["primary"], "accent": colors["accent"], "tint": colors["tint"],
		"text": colors["text"], "background": colors["background"],
		"surface": mixColor(colors["background"], "#FFFFFF", 0.5),
	}
	for _, k := range []string{"primary", "accent"} { // lekha shada ba text, je ta contrast beshi
		t["on-"+k] = t["text"]
		if contrastRatio("#FFFFFF", t[k]) >= contrastRatio(t["text"], t[k]) {
			t["on-"+k] = "#FFFFFF"
		}
	}
	out := []ContrastWarning{}
	for _, p := range [][2]string{
		{"text", "background"}, {"text", "surface"}, {"text", "tint"},
		{"on-primary", "primary"}, {"on-accent", "accent"}, {"primary", "background"},
	} {
		if r := contrastRatio(t[p[0]], t[p[1]]); r < minContrast {
			out = append(out, ContrastWarning{"theme.low_contrast", p[0], p[1], r})
		}
	}
	return out
}
