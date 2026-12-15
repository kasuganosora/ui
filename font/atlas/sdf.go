package atlas

// SDF convention shared by FreeType FT_RENDER_MODE_SDF and ttf.coverageToSDF:
// 128 (0.5) is zero distance (the outline), larger values are inside the
// glyph, smaller values are outside.
const sdfNeutral = 0.5

// decodeSDFToCoverage converts a signed distance field into the 8-bit
// grayscale coverage mask every backend's text shader expects.
//
// Decoding at insertion time (rather than in the fragment shader) keeps
// Metal, Vulkan, GL, DX9, DX11 and the Godot software backend in agreement
// without a second shader/pipeline per backend. Glyphs are cached per font +
// size in the atlas anyway, so there is no cross-size reuse to lose.
//
// The AA width comes from the local SDF gradient, the CPU equivalent of
// fwidth(sdf) * 0.5 in an MSL/GSLS shader: an SDF that changes quickly per
// pixel (a large glyph rendered small) gets a narrower transition than one
// that changes slowly. flat regions use minAA so the step stays defined.
func decodeSDFToCoverage(data []byte, w, h int) []byte {
	out := make([]byte, len(data))
	if w <= 0 || h <= 0 || len(data) == 0 {
		return out
	}
	const minAA = 1.0 / 255
	at := func(x, y int) float32 {
		if x < 0 {
			x = 0
		} else if x >= w {
			x = w - 1
		}
		if y < 0 {
			y = 0
		} else if y >= h {
			y = h - 1
		}
		i := y*w + x
		if i >= len(data) {
			return 0
		}
		return float32(data[i]) / 255
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := y*w + x
			if i >= len(data) {
				break
			}
			gx := absF(at(x+1, y)-at(x-1, y)) * 0.5
			gy := absF(at(x, y+1)-at(x, y-1)) * 0.5
			aa := max(max(gx, gy), minAA)
			t := clamp01((float32(data[i])/255 - (sdfNeutral - aa)) / (2 * aa))
			// smoothstep
			out[i] = byte(255*(t*t*(3-2*t)) + 0.5)
		}
	}
	return out
}

func absF(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

func clamp01(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
