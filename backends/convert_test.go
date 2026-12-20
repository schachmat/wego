package backends

import "testing"

func TestConvertHelpers(t *testing.T) {
	if p := ptr(42); p == nil || *p != 42 {
		t.Errorf("ptr(42) = %v", p)
	}
	assertApprox(t, "mmToM", mmToM(2.5), 0.0025)
	assertApprox(t, "msToKmh", msToKmh(5.0), 18.0)
	assertApprox(t, "kmToM", kmToM(12.5), 12500.0)
	if got := fracToPct(0.656); got != 66 {
		t.Errorf("fracToPct(0.656) = %d, want 66", got)
	}
	if got := fracToPct(0.0); got != 0 {
		t.Errorf("fracToPct(0) = %d, want 0", got)
	}
}
