package game

// OpenSimplex-like noise implementation for world generation.
// Based on the public domain OpenSimplex algorithm.

import "math"

type NoiseGen struct {
	perm    [512]int16
	permGrad[512]int16
}

var gradients2D = [][2]float64{
	{0.130526192220052, 0.99144486137381},
	{0.38268343236509, 0.923879532511287},
	{0.608761429008721, 0.793353340291235},
	{0.793353340291235, 0.608761429008721},
	{0.923879532511287, 0.38268343236509},
	{0.99144486137381, 0.130526192220051},
	{0.99144486137381, -0.130526192220051},
	{0.923879532511287, -0.38268343236509},
	{0.793353340291235, -0.608761429008721},
	{0.608761429008721, -0.793353340291235},
	{0.38268343236509, -0.923879532511287},
	{0.130526192220052, -0.99144486137381},
	{-0.130526192220052, -0.99144486137381},
	{-0.38268343236509, -0.923879532511287},
	{-0.608761429008721, -0.793353340291235},
	{-0.793353340291235, -0.608761429008721},
	{-0.923879532511287, -0.38268343236509},
	{-0.99144486137381, -0.130526192220051},
	{-0.99144486137381, 0.130526192220051},
	{-0.923879532511287, 0.38268343236509},
	{-0.793353340291235, 0.608761429008721},
	{-0.608761429008721, 0.793353340291235},
	{-0.38268343236509, 0.923879532511287},
	{-0.130526192220052, 0.99144486137381},
}

func NewNoiseGen(seed int64) *NoiseGen {
	n := &NoiseGen{}
	source := make([]int16, 256)
	for i := range source {
		source[i] = int16(i)
	}
	seed = seed*6364136223846793005 + 1442695040888963407
	seed = seed*6364136223846793005 + 1442695040888963407
	seed = seed*6364136223846793005 + 1442695040888963407
	for i := 255; i >= 0; i-- {
		seed = seed*6364136223846793005 + 1442695040888963407
		r := int((seed + 31) % int64(i+1))
		if r < 0 {
			r += i + 1
		}
		n.perm[i] = source[r]
		n.perm[i+256] = source[r]
		n.permGrad[i] = n.perm[i] % int16(len(gradients2D))
		n.permGrad[i+256] = n.permGrad[i]
		source[r] = source[i]
	}
	return n
}

func (n *NoiseGen) Eval2(x, y float64) float64 {
	const stretchConst = -0.211324865405187
	const squishConst = 0.366025403784439
	const normConst = 47.0

	stretchOffset := (x + y) * stretchConst
	xs := x + stretchOffset
	ys := y + stretchOffset

	xsb := fastFloor(xs)
	ysb := fastFloor(ys)

	squishOffset := float64(xsb+ysb) * squishConst
	xb := float64(xsb) + squishOffset
	yb := float64(ysb) + squishOffset

	xins := xs - float64(xsb)
	yins := ys - float64(ysb)

	inSum := xins + yins

	dx0 := x - xb
	dy0 := y - yb

	var value float64

	dx1 := dx0 - 1 - squishConst
	dy1 := dy0 - 0 - squishConst
	attn1 := 2 - dx1*dx1 - dy1*dy1
	if attn1 > 0 {
		attn1 *= attn1
		value += attn1 * attn1 * n.extrapolate2(xsb+1, ysb+0, dx1, dy1)
	}

	dx2 := dx0 - 0 - squishConst
	dy2 := dy0 - 1 - squishConst
	attn2 := 2 - dx2*dx2 - dy2*dy2
	if attn2 > 0 {
		attn2 *= attn2
		value += attn2 * attn2 * n.extrapolate2(xsb+0, ysb+1, dx2, dy2)
	}

	if inSum <= 1 {
		zins := 1 - inSum
		if zins > xins || zins > yins {
			if xins > yins {
				xsvExt := xsb + 1
				ysvExt := ysb - 1
				dxExt := dx0 - 1
				dyExt := dy0 + 1
				attn := 2 - dxExt*dxExt - dyExt*dyExt
				if attn > 0 {
					attn *= attn
					value += attn * attn * n.extrapolate2(xsvExt, ysvExt, dxExt, dyExt)
				}
			} else {
				xsvExt := xsb - 1
				ysvExt := ysb + 1
				dxExt := dx0 + 1
				dyExt := dy0 - 1
				attn := 2 - dxExt*dxExt - dyExt*dyExt
				if attn > 0 {
					attn *= attn
					value += attn * attn * n.extrapolate2(xsvExt, ysvExt, dxExt, dyExt)
				}
			}
		} else {
			xsvExt := xsb + 1
			ysvExt := ysb + 1
			dxExt := dx0 - 1 - 2*squishConst
			dyExt := dy0 - 1 - 2*squishConst
			attn := 2 - dxExt*dxExt - dyExt*dyExt
			if attn > 0 {
				attn *= attn
				value += attn * attn * n.extrapolate2(xsvExt, ysvExt, dxExt, dyExt)
			}
		}
	} else {
		zins := 2 - inSum
		if zins < xins || zins < yins {
			if xins > yins {
				xsvExt := xsb + 2
				ysvExt := ysb + 0
				dxExt := dx0 - 2 - 2*squishConst
				dyExt := dy0 + 0 - 2*squishConst
				attn := 2 - dxExt*dxExt - dyExt*dyExt
				if attn > 0 {
					attn *= attn
					value += attn * attn * n.extrapolate2(xsvExt, ysvExt, dxExt, dyExt)
				}
			} else {
				xsvExt := xsb + 0
				ysvExt := ysb + 2
				dxExt := dx0 + 0 - 2*squishConst
				dyExt := dy0 - 2 - 2*squishConst
				attn := 2 - dxExt*dxExt - dyExt*dyExt
				if attn > 0 {
					attn *= attn
					value += attn * attn * n.extrapolate2(xsvExt, ysvExt, dxExt, dyExt)
				}
			}
		} else {
			dxExt := dx0
			dyExt := dy0
			attn := 2 - dxExt*dxExt - dyExt*dyExt
			if attn > 0 {
				attn *= attn
				value += attn * attn * n.extrapolate2(xsb, ysb, dxExt, dyExt)
			}
		}

		xsb += 1
		ysb += 1
		dx0 = dx0 - 1 - 2*squishConst
		dy0 = dy0 - 1 - 2*squishConst
	}

	attn0 := 2 - dx0*dx0 - dy0*dy0
	if attn0 > 0 {
		attn0 *= attn0
		value += attn0 * attn0 * n.extrapolate2(xsb, ysb, dx0, dy0)
	}

	return value / normConst
}

func (n *NoiseGen) extrapolate2(xsb, ysb int, dx, dy float64) float64 {
	index := n.permGrad[(n.perm[xsb&0xFF]+int16(ysb))&0xFF]
	g := gradients2D[index]
	return g[0]*dx + g[1]*dy
}

func fastFloor(x float64) int {
	xi := int(x)
	if x < float64(xi) {
		return xi - 1
	}
	return xi
}

// OctaveNoise combines multiple noise layers for richer terrain
func (n *NoiseGen) OctaveNoise(x, y float64, octaves int, persistence, lacunarity float64) float64 {
	total := 0.0
	frequency := 1.0
	amplitude := 1.0
	maxValue := 0.0

	for i := 0; i < octaves; i++ {
		total += n.Eval2(x*frequency, y*frequency) * amplitude
		maxValue += amplitude
		amplitude *= persistence
		frequency *= lacunarity
	}
	return total / maxValue
}

// Remap noise from [-1,1] to [0,1]
func noiseToUnit(v float64) float64 {
	return (v + 1.0) * 0.5
}

// Distance from origin, normalised (used for island shaping)
func distanceFactor(cx, cy, wx, wy float64) float64 {
	dx := wx - cx
	dy := wy - cy
	d := math.Sqrt(dx*dx+dy*dy) / 300.0
	if d > 1 {
		d = 1
	}
	return d
}
