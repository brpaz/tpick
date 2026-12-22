package money

import "testing"

func TestFormat(t *testing.T) {
	for _, tc := range []struct {
		name  string
		cents int
		want  string
	}{
		{"whole euros", 500, "5.00 €"},
		{"with cents", 1234, "12.34 €"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := Format(tc.cents); got != tc.want {
				t.Errorf("Format(%d) = %q, want %q", tc.cents, got, tc.want)
			}
		})
	}
}
