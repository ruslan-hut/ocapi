package entity

import "testing"

func TestPhoneKey(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"+380671234567", "671234567"},
		{"380671234567", "671234567"},
		{"0671234567", "671234567"},
		{"+38 (067) 123-45-67", "671234567"},
		{" 067 123 45 67 ", "671234567"},
		{"671234567", "671234567"},
		{"+48 601 234 567", "601234567"},
		{"12345678", ""},
		{"", ""},
		{"no phone", ""},
	}
	for _, tc := range cases {
		if got := PhoneKey(tc.in); got != tc.want {
			t.Errorf("PhoneKey(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
