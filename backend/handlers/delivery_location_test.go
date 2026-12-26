package handlers

import "testing"

func TestParseLocation(t *testing.T) {
	ok := map[string][2]float64{
		"-6.200000, 106.816666": {-6.2, 106.816666},
		"https://www.google.com/maps/place/Apotek/@-6.1,106.7,17z/data=!3m1!4b1!4m6!3m5!8m2!3d-6.2!4d106.8": {-6.2, 106.8},
		"https://www.google.com/maps/@-6.21,106.81,15z":                                                     {-6.21, 106.81},
		"https://maps.google.com/?q=-7.25,112.75":                                                           {-7.25, 112.75},
		"https://www.google.com/maps/search/?api=1&query=-7.25%2C112.75":                                    {-7.25, 112.75},
	}
	for in, want := range ok {
		lat, lng, got := parseLocation(in)
		if !got || lat != want[0] || lng != want[1] {
			t.Errorf("%q = %v, %v, %v; mau %v", in, lat, lng, got, want)
		}
	}
	for _, in := range []string{"", "Jl. Melati No. 5", "https://maps.app.goo.gl/AbCd123", "0, 0", "200, 500"} {
		if _, _, got := parseLocation(in); got {
			t.Errorf("%q seharusnya ditolak", in)
		}
	}
}
