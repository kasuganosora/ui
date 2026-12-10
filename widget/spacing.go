package widget

import "strings"

// The macOS/AppKit spacing scale used by the widget set. A 4pt base grid with
// an 8pt primary rhythm is what the HIG control metrics land on, and it is
// also what dense desktop tools such as Proxyman use for their rows. Hosts
// should read these tokens instead of maintaining a parallel scale.
const (
	Space1 float32 = 4
	Space2 float32 = 8
	Space3 float32 = 12
	Space4 float32 = 16
	Space5 float32 = 20
	Space6 float32 = 24
	Space8 float32 = 32
)

// Control heights, from compact caption rows to toolbar-tier controls.
// ControlLarge (28pt) is the default macOS hit target; 20pt is the hard
// accessibility minimum for a compact list row.
const (
	ControlSmall   float32 = 20
	ControlRegular float32 = 24
	ControlLarge   float32 = 28
	ControlXL      float32 = 36
)

// OnGrid reports whether v lands on the 4pt spacing grid (with a small
// tolerance for CSS flex-basis fractions).
func OnGrid(v float32) bool {
	q := v / Space1
	d := q - float32(int(q+0.5))
	return d < 0.01 && d > -0.01
}

// TrackingFor is the single size-specific letter-spacing policy shared by
// Config.Tracking and the app-level text drawer. Keeping it in widget lets a
// TextDrawer's MeasureText report the same width that emitText will draw.
func TrackingFor(size float32) float32 {
	switch {
	case size <= 10:
		return size * 0.03
	case size <= 12:
		return size * 0.02
	case size <= 16:
		return 0
	case size <= 24:
		return -size * 0.01
	default:
		return -size * 0.02
	}
}

// MeasuredWidth is the width of text as the widget set draws it: font advances
// plus the size-specific tracking applied per glyph. The plain TextDrawer
// MeasureText contract stays font-only for callers that need raw metrics.
func MeasuredWidth(cfg *Config, text string, size float32) float32 {
	if cfg == nil || cfg.TextRenderer == nil || text == "" {
		return 0
	}
	w := cfg.TextRenderer.MeasureText(text, size)
	if n := len([]rune(text)); n > 1 {
		w += cfg.Tracking(size) * float32(n-1)
	}
	return w
}

// FitText clips text to a measured width budget, appending one ellipsis at
// the exact boundary. Widgets whose bounds are unknown (or headless trees
// without a TextRenderer) keep the original string.
func FitText(cfg *Config, text string, maxW, size float32) string {
	if maxW <= 0 || MeasuredWidth(cfg, text, size) <= maxW {
		return text
	}
	const dots = "…"
	avail := maxW - MeasuredWidth(cfg, dots, size)
	if avail <= 0 {
		return ""
	}
	r := []rune(text)
	lo, hi := 0, len(r)
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if MeasuredWidth(cfg, string(r[:mid]), size) <= avail {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return string(r[:lo]) + dots
}

// FitFields drops whole trailing segments rather than leaving a dangling
// separator or a half-word ellipsis. Useful for status/hint captions built
// from " · "-joined fields.
func FitFields(cfg *Config, parts []string, sep string, maxW, size float32) string {
	for n := len(parts); n > 1; n-- {
		s := strings.Join(parts[:n], sep)
		if MeasuredWidth(cfg, s, size) <= maxW {
			return s
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return FitText(cfg, parts[0], maxW, size)
}
