package hotspots

import "testing"

func TestScaleFilled(t *testing.T) {
	for bv, want := range map[int]int{0: 1, 2999: 1, 3000: 1, 9000: 3, 10000: 3, 12000: 4} {
		if got := ScaleFilled(bv); got != want {
			t.Errorf("ScaleFilled(%d) = %d, want %d", bv, got, want)
		}
	}
}

// Six months at 100 SP at a hall, then the standard rate until 3 months of it in a row bring the allowance back.
func TestHallAllowance(t *testing.T) {
	var a HallAllowance
	var got []int
	for range 7 {
		got = append(got, a.Month(2, true))
	}
	if want := []int{100, 100, 100, 100, 100, 100, 1000}; !equal(got, want) {
		t.Errorf("at a hall: %v, want %v", got, want)
	}
	second, third := a.Month(2, false), a.Month(2, false) // with the 7th month's, 3 standard months in a row
	if second != 1000 || third != 1000 || a.Left() != HallMaintenanceMonths {
		t.Errorf("3 standard months in a row don't bring the allowance back: %+v", a)
	}
	if a.Peek(2, true) != 100 || a.Left() != HallMaintenanceMonths {
		t.Error("Peek counted the month")
	}
	// Away from the hall, the standard rate.
	if (&HallAllowance{}).Month(1, false) != 500 {
		t.Error("away from a hall")
	}
}

func equal(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
