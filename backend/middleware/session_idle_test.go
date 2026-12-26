package middleware

import (
	"testing"
	"time"
)

func TestMobileIdleLimitDefaultAndEnv(t *testing.T) {
	t.Setenv("MOBILE_IDLE_HOURS", "")
	if got := mobileIdleLimit(); got != 24*time.Hour {
		t.Errorf("bawaan harus 24 jam, dapat %v", got)
	}
	t.Setenv("MOBILE_IDLE_HOURS", "12")
	if got := mobileIdleLimit(); got != 12*time.Hour {
		t.Errorf("12 jam, dapat %v", got)
	}
	for _, bad := range []string{"0", "-3", "abc"} {
		t.Setenv("MOBILE_IDLE_HOURS", bad)
		if got := mobileIdleLimit(); got != 24*time.Hour {
			t.Errorf("nilai %q harus kembali ke 24 jam, dapat %v", bad, got)
		}
	}
}
