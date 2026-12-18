package render

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// The rounded-rect SDF is duplicated in five shader languages (MSL, GLSL and
// HLSL). Metal is the reference implementation: every backend's SDF must be
// mathematically the same function, use the same AA band and receive radii and
// rect sizes in the same physical-pixel space. These tests compare shader text
// after normalising only language syntax (vec2/float2, variable names,
// comments and whitespace), so a backend that drifts from Metal fails here
// even though most backends cannot be exercised on the development machine.

var (
	sdfBodyRe  = regexp.MustCompile(`(?s)float\s+rounded(?:Rect|Box)SDF\s*\([^)]*\)\s*\{([^}]*)\}`)
	commentRe  = regexp.MustCompile(`(?m)//[^\n]*`)
	vec2Re     = regexp.MustCompile(`\b(?:float2|vec2)\b`)
	radNameRe  = regexp.MustCompile(`\b(?:radius|rad)\b`)
	halfSizeRe = regexp.MustCompile(`\bhalfSize\b`)
	vecRadRe   = regexp.MustCompile(`V2\((R|R,\s*R)\)`)
	scalarMax  = regexp.MustCompile(`max\(q,\s*0\.0\)`)
	spaceRe    = regexp.MustCompile(`\s+`)
	// Go files keep shader sources in raw string literals assigned to a name.
	goShaderRe = regexp.MustCompile("(?ms)^\\s*(?:const\\s+)?(\\w+)\\s*(?::=|=)\\s*`(.*?)`")
	mslFragRe  = regexp.MustCompile(`(?m)^fragment float4 (\w+)`)
	sdfUseRe   = regexp.MustCompile(`rounded(?:Rect|Box)SDF\(p,`)
	hardAARe   = regexp.MustCompile(`\baa\s*=\s*fwidth\(dist\)\s*;`)
	shadowAARe = regexp.MustCompile(`\baa\s*=\s*max\(fwidth\(dist\),\s*0\.5\)\s*;`)
)

// normalizeSDF collapses syntax differences without touching the maths, so
// the body can be compared byte-for-byte against Metal's implementation.
func normalizeSDF(body string) string {
	s := commentRe.ReplaceAllString(body, "")
	s = vec2Re.ReplaceAllString(s, "V2")
	s = radNameRe.ReplaceAllString(s, "R")
	s = halfSizeRe.ReplaceAllString(s, "b")
	s = vecRadRe.ReplaceAllString(s, "V2(R)")
	s = scalarMax.ReplaceAllString(s, "max(q, V2(0.0))")
	return spaceRe.ReplaceAllString(s, "")
}

type sdfUnit struct {
	name   string
	src    string
	shadow bool
}

func collectSDFUnits(t *testing.T) []sdfUnit {
	t.Helper()
	var units []sdfUnit
	goFiles := []string{
		"metal/shaders.go",
		"gl/shader.go",
		"dx9/backend.go",
		"dx11/backend.go",
	}
	for _, file := range goFiles {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatalf("read %s: %v", file, err)
		}
		for _, m := range goShaderRe.FindAllStringSubmatch(string(data), -1) {
			name, src := m[1], m[2]
			if !sdfUseRe.MatchString(src) {
				continue
			}
			// metalShaderSource holds every MSL pipeline in one literal; split
			// it so each fragment shader is checked as its own unit.
			frags := mslFragRe.FindAllStringSubmatchIndex(src, -1)
			if len(frags) > 0 {
				for i, f := range frags {
					end := len(src)
					if i+1 < len(frags) {
						end = frags[i+1][0]
					}
					chunk := src[f[0]:end]
					if !sdfUseRe.MatchString(chunk) {
						continue // textFragment uses atlas coverage, not the SDF
					}
					units = append(units, sdfUnit{
						name:   file + "#" + src[f[2]:f[3]],
						src:    chunk,
						shadow: strings.Contains(strings.ToLower(src[f[2]:f[3]]), "shadow"),
					})
				}
				continue
			}
			units = append(units, sdfUnit{
				name:   file + "#" + name,
				src:    src,
				shadow: strings.Contains(strings.ToLower(name), "shadow"),
			})
		}
	}
	for _, file := range []string{
		"vulkan/shaders/rect.frag.glsl",
		"vulkan/shaders/textured.frag.glsl",
		"vulkan/shaders/shadow.frag.glsl",
	} {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatalf("read %s: %v", file, err)
		}
		units = append(units, sdfUnit{
			name:   file,
			src:    string(data),
			shadow: strings.Contains(file, "shadow"),
		})
	}
	return units
}

// TestAllBackendsUseMetalsRoundedRectSDF pins the SDF body: the same quadrant
// radius selection (r.z/r.y/r.w/r.x), the same abs(p)-b+r construction and
// the same min/max + length distance. Metal's own body is the oracle.
func TestAllBackendsUseMetalsRoundedRectSDF(t *testing.T) {
	metal, err := os.ReadFile("metal/shaders.go")
	if err != nil {
		t.Fatal(err)
	}
	wantBodies := sdfBodyRe.FindAllStringSubmatch(string(metal), -1)
	if len(wantBodies) != 1 {
		t.Fatalf("metal/shaders.go has %d SDF definitions, want exactly 1", len(wantBodies))
	}
	want := normalizeSDF(wantBodies[0][1])

	files := []string{
		"gl/shader.go",
		"dx9/backend.go",
		"dx11/backend.go",
		"vulkan/shaders/rect.frag.glsl",
		"vulkan/shaders/textured.frag.glsl",
		"vulkan/shaders/shadow.frag.glsl",
	}
	total := 0
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatalf("read %s: %v", file, err)
		}
		bodies := sdfBodyRe.FindAllStringSubmatch(string(data), -1)
		if len(bodies) == 0 {
			t.Errorf("%s contains no rounded-rect SDF", file)
		}
		for i, b := range bodies {
			total++
			if got := normalizeSDF(b[1]); got != want {
				t.Errorf("%s SDF #%d differs from Metal:\n got %s\nwant %s", file, i+1, got, want)
			}
		}
	}
	if total < 11 {
		t.Errorf("only %d fallback SDF definitions checked; a shader was probably missed", total)
	}
}

// TestSDFNormalizationCatchesDivergence proves the normaliser only strips
// language syntax: changing an actual SDF term must still fail the comparison.
func TestSDFNormalizationCatchesDivergence(t *testing.T) {
	metal, err := os.ReadFile("metal/shaders.go")
	if err != nil {
		t.Fatal(err)
	}
	body := sdfBodyRe.FindAllStringSubmatch(string(metal), -1)[0][1]
	want := normalizeSDF(body)
	for _, tc := range []struct{ name, from, to string }{
		{"corner quadrant", "r.z : r.y", "r.x : r.y"},
		{"signed distance", "min(max(q.x, q.y), 0.0)", "max(max(q.x, q.y), 0.0)"},
		{"radius offset", "- b + float2(radius)", "+ b + float2(radius)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mutated := strings.Replace(body, tc.from, tc.to, 1)
			if mutated == body {
				t.Fatalf("mutation %q did not apply", tc.name)
			}
			if got := normalizeSDF(mutated); got == want {
				t.Errorf("normalised mutated SDF still equals Metal: %s", got)
			}
		})
	}
	if hardAARe.MatchString("float aa = max(fwidth(dist), 0.5);") {
		t.Error("surface AA regex accepted the shadow AA band")
	}
}

// TestAllBackendsUseMetalsAAFormula pins the anti-aliasing contract. Hard
// surfaces (rect, image, blur) use an outside-only band with plain fwidth;
// shadows use a symmetric band with a 0.5px floor, exactly like Metal's
// shadowFragment. A floor or a symmetric band on the scrim pipeline would
// widen or shift the visible corner AA relative to Metal.
func TestAllBackendsUseMetalsAAFormula(t *testing.T) {
	units := collectSDFUnits(t)
	if len(units) < 12 {
		t.Fatalf("only %d SDF shader units found, expected at least 12", len(units))
	}
	seenHard, seenShadow := 0, 0
	for _, u := range units {
		t.Run(u.name, func(t *testing.T) {
			if !strings.Contains(u.src, "1.0 - smoothstep(0.0, aa, dist)") &&
				!strings.Contains(u.src, "1.0 - smoothstep(-aa, aa, dist)") {
				t.Fatal("no SDF AA smoothstep found")
			}
			if u.shadow {
				seenShadow++
				if !shadowAARe.MatchString(u.src) {
					t.Error("shadow AA must be max(fwidth(dist), 0.5), like Metal's shadowFragment")
				}
				if !strings.Contains(u.src, "1.0 - smoothstep(-aa, aa, dist)") {
					t.Error("shadow hard edge must use the symmetric AA band")
				}
				return
			}
			seenHard++
			if !hardAARe.MatchString(u.src) {
				t.Error("surface AA must be fwidth(dist) with no floor, like Metal's rectFragment/imageFragment/blurFragment")
			}
			if strings.Contains(u.src, "max(fwidth(dist)") || strings.Contains(u.src, "smoothstep(-aa, aa, dist)") {
				t.Error("surface pipeline uses the shadow AA band instead of Metal's outside-only band")
			}
			if !strings.Contains(u.src, "1.0 - smoothstep(0.0, aa, dist)") {
				t.Error("surface pipeline is missing Metal's outside-only AA band")
			}
		})
	}
	if seenHard < 8 || seenShadow < 4 {
		t.Errorf("checked %d surface and %d shadow pipelines; expected at least 8 and 4", seenHard, seenShadow)
	}
}

// TestBlurFallbackSDFGeometryMatchesMetal makes sure every scrim reaches an
// SDF pipeline with the same 1px AA pad, physical-pixel rect size and DPI-
// scaled radii that Metal's drawBlur and drawRect use.
func TestBlurFallbackSDFGeometryMatchesMetal(t *testing.T) {
	checks := []struct {
		file string
		want []string
	}{
		{
			file: "metal/backend.go",
			want: []string{
				"const pad = float32(1.0)",
				"uvL, uvT = -pad/r.Width, -pad/r.Height",
				"RectW:      w,",
				"Corners: bl.ClampedCorners()",
			},
		},
		{
			file: "vulkan/render_commands.go",
			want: []string{
				"pad := float32(1.0)",
				"uvL := -pad / w",
				"RectW: w * s, RectH: h * s",
				"RadiusTL:    rect.Corners.TopLeft * s",
				"Corners: c.Blur.ClampedCorners()",
				"b.rectPipeline",
			},
		},
		{
			file: "gl/backend.go",
			want: []string{
				"pad := float32(1.0)",
				"uvL := -pad / w",
				"RectW: w * s, RectH: h * s",
				"RadiusTL: rect.Corners.TopLeft * s",
				"Corners: c.Blur.ClampedCorners()",
			},
		},
		{
			file: "dx9/backend.go",
			want: []string{
				"pad := float32(1.0)",
				"uvL := -pad / w",
				"RectW: w * s, RectH: h * s",
				"RadiusTL: rect.Corners.TopLeft * s",
				"Corners: c.Blur.ClampedCorners()",
			},
		},
		{
			file: "dx11/backend.go",
			want: []string{
				"pad := float32(1.0)",
				"uvL := -pad / w",
				"RectW: w * s, RectH: h * s",
				"RadiusTL: rect.Corners.TopLeft * s",
				"Corners: c.Blur.ClampedCorners()",
			},
		},
	}
	for _, c := range checks {
		t.Run(c.file, func(t *testing.T) {
			data, err := os.ReadFile(c.file)
			if err != nil {
				t.Fatal(err)
			}
			for _, marker := range c.want {
				if !strings.Contains(string(data), marker) {
					t.Errorf("%s is missing %q", c.file, marker)
				}
			}
		})
	}
}
