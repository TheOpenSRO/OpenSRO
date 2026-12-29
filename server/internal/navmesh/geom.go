package navmesh

import "math"

// V2 is a point or vector in a region's plan (x, z).
type V2 struct{ X, Y float64 }

// V3 is a point in a region's local space (x, height, z).
type V3 struct{ X, Y, Z float64 }

func (a V2) Add(b V2) V2      { return V2{a.X + b.X, a.Y + b.Y} }
func (a V2) Sub(b V2) V2      { return V2{a.X - b.X, a.Y - b.Y} }
func (a V2) Mul(k float64) V2 { return V2{a.X * k, a.Y * k} }
func (a V2) Dot(b V2) float64 { return a.X*b.X + a.Y*b.Y }

func (a V2) Len() float64       { return math.Hypot(a.X, a.Y) }
func (a V2) Len2() float64      { return a.X*a.X + a.Y*a.Y }
func (a V2) Dist(b V2) float64  { return a.Sub(b).Len() }
func (a V2) Dist2(b V2) float64 { return a.Sub(b).Len2() }
func (a V2) Norm() V2 {
	l := a.Len()
	if l == 0 {
		return V2{}
	}
	return a.Mul(1 / l)
}
func (a V3) Dist(b V3) float64 {
	return math.Sqrt((a.X-b.X)*(a.X-b.X) + (a.Y-b.Y)*(a.Y-b.Y) + (a.Z-b.Z)*(a.Z-b.Z))
}
func (a V3) Plan() V2 { return V2{a.X, a.Z} }

const cmpEpsilon = 0.00001

// planeHeight is NavGraph._plane_height: the triangle's plane at (x, z),
// NaN for a triangle that is a line in plan.
func planeHeight(a, b, c V3, x, z float64) float64 {
	v0x, v0z := c.X-a.X, c.Z-a.Z
	v1x, v1z := b.X-a.X, b.Z-a.Z
	den := v0x*v1z - v1x*v0z
	if math.Abs(den) < 0.000001 {
		return math.NaN()
	}
	u := ((x-a.X)*v1z - v1x*(z-a.Z)) / den
	v := (v0x*(z-a.Z) - (x-a.X)*v0z) / den
	return a.Y + u*(c.Y-a.Y) + v*(b.Y-a.Y)
}

// triangleHeight is NavGraph._triangle_height: NaN outside the triangle in
// plan (a 0.0001 tolerance so a shared edge belongs to one).
func triangleHeight(a, b, c V3, x, z float64) float64 {
	v0x, v0z := c.X-a.X, c.Z-a.Z
	v1x, v1z := b.X-a.X, b.Z-a.Z
	v2x, v2z := x-a.X, z-a.Z
	den := v0x*v1z - v1x*v0z
	if math.Abs(den) < 0.000001 {
		return math.NaN()
	}
	u := (v2x*v1z - v1x*v2z) / den
	v := (v0x*v2z - v2x*v0z) / den
	const eps = 0.0001
	if u < -eps || v < -eps || u+v > 1+eps {
		return math.NaN()
	}
	return a.Y + u*(c.Y-a.Y) + v*(b.Y-a.Y)
}

// triangleMargin is NavGraph._triangle_margin.
func triangleMargin(a, b, c V3, x, z float64) float64 {
	v0x, v0z := c.X-a.X, c.Z-a.Z
	v1x, v1z := b.X-a.X, b.Z-a.Z
	den := v0x*v1z - v1x*v0z
	if math.Abs(den) < 0.000001 {
		return math.Inf(-1)
	}
	u := ((x-a.X)*v1z - v1x*(z-a.Z)) / den
	v := ((v0x)*(z-a.Z) - (x-a.X)*v0z) / den
	return math.Min(math.Min(u, v), 1-u-v)
}
