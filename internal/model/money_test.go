package model

import "testing"

func TestFormatMXN(t *testing.T) {
	cases := []struct {
		cents int64
		want  string
	}{
		{0, "$0.00"},
		{5, "$0.05"},
		{100, "$1.00"},
		{123456789, "$1,234,567.89"},
		{1234567, "$12,345.67"},
		{-500, "-$5.00"},
		{999, "$9.99"},
	}
	for _, c := range cases {
		if got := FormatMXN(c.cents); got != c.want {
			t.Errorf("FormatMXN(%d) = %q, want %q", c.cents, got, c.want)
		}
	}
}

func TestParseMXN(t *testing.T) {
	cases := []struct {
		in   string
		want int64
	}{
		{"$12,345.67", 1234567},
		{"12345.67", 1234567},
		{"12345", 1234500},
		{"1234.5", 123450},
		{"$0.05", 5},
		{"-$5.00", -500},
		{"  $1,000.00  ", 100000},
	}
	for _, c := range cases {
		got, err := ParseMXN(c.in)
		if err != nil {
			t.Errorf("ParseMXN(%q) unexpected error: %v", c.in, err)
			continue
		}
		if got != c.want {
			t.Errorf("ParseMXN(%q) = %d, want %d", c.in, got, c.want)
		}
	}
}

func TestParseMXNErrors(t *testing.T) {
	for _, in := range []string{"", "abc", "$", "12.34.56"} {
		if _, err := ParseMXN(in); err == nil {
			t.Errorf("ParseMXN(%q) expected error, got nil", in)
		}
	}
}

func TestFormatParseRoundTrip(t *testing.T) {
	for _, cents := range []int64{0, 1, 99, 100, 123456789, -4200} {
		got, err := ParseMXN(FormatMXN(cents))
		if err != nil {
			t.Fatalf("ParseMXN(FormatMXN(%d)) error: %v", cents, err)
		}
		if got != cents {
			t.Errorf("round trip %d -> %q -> %d", cents, FormatMXN(cents), got)
		}
	}
}
