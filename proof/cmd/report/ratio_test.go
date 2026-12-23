package main

import (
	"math"
	"testing"
)

func TestTheRangeOfARatio(t *testing.T) {
	got := ratioOf([]float64{110, 121, 100}, []float64{100, 100, 100})
	want := ratio{middle: 1.1, low: 0.8681, high: 1.3939, pairs: 3}
	for name, pair := range map[string][2]float64{"middle": {got.middle, want.middle}, "low": {got.low, want.low}, "high": {got.high, want.high}} {
		if math.Abs(pair[0]-pair[1]) > 0.001 {
			t.Errorf("%s: got %.4f, want %.4f", name, pair[0], pair[1])
		}
	}
}

func TestOnePairGivesNoRange(t *testing.T) {
	if got := ratioOf([]float64{1}, []float64{1}); got.low >= 1 || got.high <= 1 || got.within(0.05) {
		t.Errorf("one pair must not pass: %v", got)
	}
}

func TestALossAtTheUnfavourableEnd(t *testing.T) {
	quiet := ratio{middle: 1, low: 0.96, high: 1.04, pairs: 10}
	slower := ratio{middle: 0.97, low: 0.94, high: 1, pairs: 10}
	longer := ratio{middle: 1.05, low: 1, high: 1.11, pairs: 10}
	for name, c := range map[string]struct {
		line    line
		control [3]ratio
		want    string
	}{
		"a win":                          {line{rate: ratio{low: 1.0, pairs: 10}, half: ratio{high: 1.1}, high: ratio{high: 1.1}}, [3]ratio{quiet, quiet, quiet}, "passed"},
		"rate too low":                   {line{rate: ratio{middle: 1.2, low: 0.99, pairs: 10}, half: ratio{high: 1}, high: ratio{high: 1}}, [3]ratio{quiet, quiet, quiet}, "**loss**"},
		"time too long":                  {line{rate: ratio{low: 2, pairs: 10}, half: ratio{high: 1}, high: ratio{high: 1.11}}, [3]ratio{quiet, quiet, quiet}, "**loss**"},
		"nothing measured":               {line{rate: ratioOf(nil, nil), half: ratioOf(nil, nil), high: ratioOf(nil, nil)}, [3]ratio{quiet, quiet, quiet}, tooFew},
		"one control":                    {line{rate: ratio{low: 2, pairs: 10}, half: ratio{high: 1}, high: ratio{high: 1}}, [3]ratio{ratioOf([]float64{1}, []float64{1}), quiet, quiet}, tooFew},
		"OPA differs in its rate":        {line{rate: ratio{low: 4, pairs: 10}, half: ratio{high: 0.1}, high: ratio{high: 0.1}}, [3]ratio{slower, quiet, quiet}, unsteady},
		"OPA differs in its time at 50%": {line{rate: ratio{low: 4, pairs: 10}, half: ratio{high: 0.1}, high: ratio{high: 0.1}}, [3]ratio{quiet, longer, quiet}, unsteady},
		"OPA differs in its time at 75%": {line{rate: ratio{low: 4, pairs: 10}, half: ratio{high: 0.1}, high: ratio{high: 0.1}}, [3]ratio{quiet, quiet, longer}, unsteady},
	} {
		c.line.control = c.control
		if got := c.line.verdict(); got != c.want {
			t.Errorf("%s: got %s, want %s", name, got, c.want)
		}
	}
}
