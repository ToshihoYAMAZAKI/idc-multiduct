package pkg

import (
	"math"
	"sort"
)

type Point2D struct {
	X, Y float64
}

type ZProfile struct {
	Dist float64 // 始点からの平面累積距離
	Z    float64 // 高さ（管底高や管中心高）
}

// Merge3DPath は平面折れ点と縦断変化点を統合し、最小限の3D座標リストを返す
func Merge3DPath(xyPoints []Point2D, zProfiles []ZProfile) []Point3D {
	if len(xyPoints) < 2 || len(zProfiles) == 0 {
		return nil
	}

	// 1. 平面頂点の累積距離を計算
	xyDists := make([]float64, len(xyPoints))
	xyDists[0] = 0.0
	for i := 1; i < len(xyPoints); i++ {
		dx := xyPoints[i].X - xyPoints[i-1].X
		dy := xyPoints[i].Y - xyPoints[i-1].Y
		xyDists[i] = xyDists[i-1] + math.Hypot(dx, dy)
	}
	totalLen := xyDists[len(xyDists)-1]

	// 2. すべての変化点距離を収集（平面端点の範囲内に限定）
	var allDists []float64
	allDists = append(allDists, xyDists...)
	for _, zp := range zProfiles {
		if zp.Dist >= 0 && zp.Dist <= totalLen {
			allDists = append(allDists, zp.Dist)
		}
	}

	// 3. 距離順にソートし、重複（誤差1mm未満）を排除
	sort.Float64s(allDists)
	var uniqueDists []float64
	const eps = 1e-3 // 1mmの許容誤差
	for _, d := range allDists {
		if len(uniqueDists) == 0 || math.Abs(d-uniqueDists[len(uniqueDists)-1]) > eps {
			uniqueDists = append(uniqueDists, d)
		}
	}

	// 4. 各距離における (X, Y) と Z を線形補間で算出
	result := make([]Point3D, len(uniqueDists))
	for i, d := range uniqueDists {
		x, y := interpolateXY(xyPoints, xyDists, d)
		z := interpolateZ(zProfiles, d)
		result[i] = Point3D{X: x, Y: y, Z: z}
	}

	return result
}

// 平面線分上の距離 d における (X, Y) を線形補間
func interpolateXY(pts []Point2D, dists []float64, d float64) (float64, float64) {
	if d <= 0 {
		return pts[0].X, pts[0].Y
	}
	last := len(pts) - 1
	if d >= dists[last] {
		return pts[last].X, pts[last].Y
	}
	// 二分探索で該当区間を特定
	idx := sort.SearchFloat64s(dists, d)
	if dists[idx] == d {
		return pts[idx].X, pts[idx].Y
	}
	p0, p1 := pts[idx-1], pts[idx]
	d0, d1 := dists[idx-1], dists[idx]
	t := (d - d0) / (d1 - d0)
	return p0.X + t*(p1.X-p0.X), p0.Y + t*(p1.Y-p0.Y)
}

// 縦断線上の距離 d における Z を線形補間
func interpolateZ(profiles []ZProfile, d float64) float64 {
	if d <= profiles[0].Dist {
		return profiles[0].Z
	}
	last := len(profiles) - 1
	if d >= profiles[last].Dist {
		return profiles[last].Z
	}
	for i := 1; i <= last; i++ {
		if d <= profiles[i].Dist {
			p0, p1 := profiles[i-1], profiles[i]
			t := (d - p0.Dist) / (p1.Dist - p0.Dist)
			return p0.Z + t*(p1.Z-p0.Z)
		}
	}
	return profiles[last].Z
}
