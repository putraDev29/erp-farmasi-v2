package services

import (
	"reflect"
	"testing"
)

func TestPlanBatchTake(t *testing.T) {
	cases := []struct {
		name            string
		current, picked []float64
		qty             float64
		want            []float64
	}{
		{"FEFO biasa", []float64{5, 10}, []float64{0, 0}, 7, []float64{5, 2}},
		{"batch terdekat sudah discan picker", []float64{5, 10}, []float64{5, 0}, 7, []float64{0, 7}},
		{"batch discan sebagian", []float64{5, 10}, []float64{3, 0}, 7, []float64{2, 5}},
		{"batch lain tidak cukup", []float64{5, 4}, []float64{5, 0}, 6, []float64{2, 4}},
		{"stok batch kurang", []float64{2}, []float64{0}, 5, []float64{2}},
	}
	for _, c := range cases {
		if got := planBatchTake(c.current, c.picked, c.qty); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: dapat %v, harusnya %v", c.name, got, c.want)
		}
	}
}
