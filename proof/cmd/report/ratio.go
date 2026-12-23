package main

import (
	"fmt"
	"math"
)

type ratio struct {
	middle, low, high float64
	pairs             int
}

var quantiles = []float64{12.706, 4.303, 3.182, 2.776, 2.571, 2.447, 2.365, 2.306, 2.262, 2.228, 2.201, 2.179, 2.160, 2.145, 2.131, 2.120, 2.110, 2.101, 2.093,
	2.086, 2.080, 2.074, 2.069, 2.064, 2.060, 2.056, 2.052, 2.048, 2.045, 2.042}

func ratioOf(above, below []float64) ratio {
	n := float64(len(above))
	if n < 2 {
		return ratio{math.NaN(), math.NaN(), math.NaN(), len(above)}
	}
	sum, squares := 0.0, 0.0
	for i := range above {
		sum += math.Log(above[i] / below[i])
	}
	mean := sum / n
	for i := range above {
		difference := math.Log(above[i]/below[i]) - mean
		squares += difference * difference
	}
	half := quantiles[min(len(above)-1, len(quantiles))-1] * math.Sqrt(squares/(n-1)/n)
	return ratio{math.Exp(mean), math.Exp(mean - half), math.Exp(mean + half), len(above)}
}

func (r ratio) String() string {
	if math.IsNaN(r.middle) {
		return "not measured"
	}
	return fmt.Sprintf("%.3f (%.3f to %.3f)", r.middle, r.low, r.high)
}

func (r ratio) within(share float64) bool {
	return r.low > 1-share && r.high < 1+share
}
