package schedule

import (
	"math"
	"strconv"
	"testing"
)

func TestValidateCadence(t *testing.T) {
	t.Parallel()

	valid := []string{
		"reactive",
		"daily",
		"weekly",
		"monthly",
		"custom",
		"0 9 * * *",
		"*/15 * * * *",
	}

	for _, cadence := range valid {
		if err := ValidateCadence(cadence); err != nil {
			t.Fatalf("expected cadence %q to be valid, got error: %v", cadence, err)
		}
	}

	invalid := []string{"", "every-day", "* * * *", "0 0 1 1 1 1"}
	for _, cadence := range invalid {
		if err := ValidateCadence(cadence); err == nil {
			t.Fatalf("expected cadence %q to be invalid", cadence)
		}
	}
}

func TestCronSteppedRanges(t *testing.T) {
	t.Parallel()

	for _, expr := range []string{
		"0-60/61 * * * *",
		"0 1-24/12 * * *",
		"0 0 0-31/32 * *",
		"0 0 * 1-13/13 *",
		"0 0 * * 1-7/2,6-8/3",
	} {
		if ValidateCadence(expr) == nil || IsCronCadence(expr) {
			t.Errorf("accepted invalid range in %q", expr)
		}
	}

	for _, step := range []string{"60", strconv.Itoa(math.MaxInt)} {
		expr := "5-59/" + step + " * * * 1-7/2"
		if err := ValidateCadence(expr); err != nil {
			t.Errorf("ValidateCadence(%q): %v", expr, err)
		}
	}
}
