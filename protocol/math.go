package protocol

import "math"

func float32Value(val uint32) float64 {
	return float64(math.Float32frombits(val))
}

func isFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}
