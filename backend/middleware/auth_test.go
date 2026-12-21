package middleware

import "testing"

func TestAppOnlyRoles(t *testing.T) {
	for _, c := range []struct {
		roles []string
		want  bool
	}{
		{[]string{"Gudang"}, false}, {[]string{"Checker"}, false}, {[]string{"Sales"}, true}, {[]string{"Sopir"}, true},
		{[]string{"Sales", "Keuangan"}, false}, {[]string{"Kasir"}, false}, {[]string{"SuperAdmin"}, false}, {nil, false},
	} {
		if got := AppOnlyRoles(c.roles); got != c.want {
			t.Errorf("%v: %v, mau %v", c.roles, got, c.want)
		}
	}
}
