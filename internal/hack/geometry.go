package hack

import (
	"math"

	"github.com/go-gl/mathgl/mgl32"
)

// Bedrock yaw is 0 facing +Z and grows towards -X. Positive pitch looks down.
func lookDir(yaw, pitch float32) mgl32.Vec3 {
	y, p := float64(yaw)*math.Pi/180, float64(pitch)*math.Pi/180
	return mgl32.Vec3{
		float32(-math.Sin(y) * math.Cos(p)),
		float32(-math.Sin(p)),
		float32(math.Cos(y) * math.Cos(p)),
	}
}

func lookAt(from, to mgl32.Vec3) (yaw, pitch float32) {
	d := to.Sub(from)
	yaw = float32(-math.Atan2(float64(d[0]), float64(d[2])) * 180 / math.Pi)
	pitch = float32(-math.Atan2(float64(d[1]), math.Hypot(float64(d[0]), float64(d[2]))) * 180 / math.Pi)
	return yaw, pitch
}

// angleDiff returns a-b wrapped to [-180, 180).
func angleDiff(a, b float32) float32 {
	d := math.Mod(float64(a-b)+180, 360)
	if d < 0 {
		d += 360
	}
	return float32(d - 180)
}

func abs32(v float32) float32 {
	return float32(math.Abs(float64(v)))
}

func blockFloor(v float32) int32 {
	return int32(math.Floor(float64(v)))
}

func b2f(b bool) float32 {
	if b {
		return 1
	}
	return 0
}

func distanceToBox(p, lo, hi mgl32.Vec3) float32 {
	var d mgl32.Vec3
	for i := range d {
		d[i] = max(lo[i]-p[i], 0, p[i]-hi[i])
	}
	return d.Len()
}

// rayBox is the slab test. It returns the distance along d at which the ray enters the box.
func rayBox(o, d, lo, hi mgl32.Vec3) (float32, bool) {
	tmin, tmax := float32(0), float32(math.MaxFloat32)
	for i := 0; i < 3; i++ {
		if math.Abs(float64(d[i])) < 1e-8 {
			if o[i] < lo[i] || o[i] > hi[i] {
				return 0, false
			}
			continue
		}
		inv := 1 / d[i]
		t1, t2 := (lo[i]-o[i])*inv, (hi[i]-o[i])*inv
		if t1 > t2 {
			t1, t2 = t2, t1
		}
		tmin = max(tmin, t1)
		tmax = min(tmax, t2)
		if tmin > tmax {
			return 0, false
		}
	}
	return tmin, true
}

func scaleMotion(v mgl32.Vec3, horizontal, vertical float32) mgl32.Vec3 {
	return mgl32.Vec3{v[0] * horizontal, v[1] * vertical, v[2] * horizontal}
}
