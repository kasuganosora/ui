package ttf

// coverageToSDF converts the outline rasterizer's 8-bit coverage mask into an
// 8-bit signed distance field with the same encoding FreeType uses for
// FT_RENDER_MODE_SDF: 128 (0.5) is the outline, larger is inside, smaller is
// outside. atlas.decodeSDFToCoverage is the inverse operation.
//
// The distance transform is the exact O(n) squared euclidean distance
// transform (Felzenszwalb & Huttenlocher), applied to the inside and outside
// masks separately so the sign is well defined at the outline.
func coverageToSDF(coverage []byte, w, h int) []byte {
	if w <= 0 || h <= 0 || len(coverage) == 0 {
		return nil
	}
	const inf = float32(1e30)
	// spread maps `spread` pixels of distance onto the half-range [0, 0.5].
	const spread = float32(8)

	n := w * h
	in := make([]float32, n)
	out := make([]float32, n)
	for i := 0; i < n && i < len(coverage); i++ {
		if coverage[i] >= 128 {
			in[i], out[i] = 0, inf
		} else {
			in[i], out[i] = inf, 0
		}
	}
	dIn := edt2d(in, w, h)
	dOut := edt2d(out, w, h)

	sdf := make([]byte, n)
	for i := 0; i < n && i < len(coverage); i++ {
		// Signed distance to the outline, not to the nearest pixel centre:
		// the outline lies half a pixel between the inside and outside pixel,
		// so subtract 0.5. Without it no SDF value ever lands on the 0.5
		// neutral boundary and the decoder quantizes straight to 0/255.
		var signed float32
		if coverage[i] >= 128 {
			signed = sqrtF(dOut[i]) - 0.5
		} else {
			signed = -(sqrtF(dIn[i]) - 0.5)
		}
		if signed > spread {
			signed = spread
		} else if signed < -spread {
			signed = -spread
		}
		v := 0.5 + signed/(2*spread)
		if v < 0 {
			v = 0
		} else if v > 1 {
			v = 1
		}
		sdf[i] = byte(v*255 + 0.5)
	}
	return sdf
}

func sqrtF(v float32) float32 {
	if v <= 0 {
		return 0
	}
	// Newton iterations are plenty for pixel distances (integer squared values).
	x := v
	if x < 1 {
		x = 1
	}
	for i := 0; i < 12; i++ {
		x = (x + v/x) * 0.5
	}
	return x
}

func edt2d(f []float32, w, h int) []float32 {
	d := make([]float32, w*h)
	maxN := w
	if h > maxN {
		maxN = h
	}
	bufF := make([]float32, maxN)
	bufD := make([]float32, maxN)
	v := make([]int, maxN)
	z := make([]float32, maxN+1)

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			bufF[x] = f[y*w+x]
		}
		edt1d(bufF, bufD, v, z, w)
		for x := 0; x < w; x++ {
			d[y*w+x] = bufD[x]
		}
	}
	for x := 0; x < w; x++ {
		for y := 0; y < h; y++ {
			bufF[y] = d[y*w+x]
		}
		edt1d(bufF, bufD, v, z, h)
		for y := 0; y < h; y++ {
			d[y*w+x] = bufD[y]
		}
	}
	return d
}

// edt1d computes min_q ((p-q)^2 + f[q]) for p=0..n-1.
func edt1d(f, d []float32, v []int, z []float32, n int) {
	const inf = float32(1e30)
	k := 0
	v[0] = 0
	z[0] = -inf
	z[1] = inf
	for q := 1; q < n; q++ {
		var s float32
		for {
			s = ((f[q] + float32(q*q)) - (f[v[k]] + float32(v[k]*v[k]))) /
				float32(2*q-2*v[k])
			if s > z[k] || k == 0 {
				break
			}
			k--
		}
		k++
		v[k] = q
		z[k] = s
		z[k+1] = inf
	}
	k = 0
	for q := 0; q < n; q++ {
		for z[k+1] < float32(q) {
			k++
		}
		delta := float32(q - v[k])
		d[q] = delta*delta + f[v[k]]
	}
}
