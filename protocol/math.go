package protocol

import "math"

func float32Value(val uint32) float64 {
	return float64(math.Float32frombits(val))
}
