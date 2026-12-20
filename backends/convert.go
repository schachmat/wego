package backends

import "math"

func ptr[T any](v T) *T { return &v }

func mmToM(mm float64) float32 { return float32(mm / 1000.0) }

func msToKmh(ms float64) float32 { return float32(ms * 3.6) }

func kmToM(km float64) float32 { return float32(km * 1000.0) }

func fracToPct(f float64) int { return int(math.Round(f * 100.0)) }
