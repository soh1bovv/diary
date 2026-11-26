package money

import (
	"strings"
	"testing"
)

func sp(s string) string { return strings.ReplaceAll(s, " ", " ") }

func TestFormat(t *testing.T) {
	tests := []struct {
		minor int64
		cur   string
		want  string
	}{
		{638000, TJS, "6 380 сом."},
		{32000, USD, "320 $"},
		{0, TJS, "0 сом."},
		{1400, TJS, "14 сом."},
		{125050, TJS, "1 250,50 сом."},
		{5, TJS, "0,05 сом."},
		{100000000, TJS, "1 000 000 сом."},
		{-65000, TJS, "−650 сом."},
		{99999, USD, "999,99 $"},
	}
	for _, tt := range tests {
		if got := Format(tt.minor, tt.cur); got != sp(tt.want) {
			t.Errorf("Format(%d,%s)=%q, want %q", tt.minor, tt.cur, got, sp(tt.want))
		}
	}
}

func TestSignedNeg(t *testing.T) {
	if got := Signed(312000, TJS); got != sp("+3 120 сом.") {
		t.Errorf("Signed=%q", got)
	}
	if got := Signed(-160, TJS); got != sp("−1,60 сом.") {
		t.Errorf("Signed neg=%q", got)
	}
	if got := Signed(0, TJS); got != sp("0 сом.") {
		t.Errorf("Signed zero=%q", got)
	}
	if got := Neg(1400); got != "−14" {
		t.Errorf("Neg=%q", got)
	}
	if got := Neg(65000); got != "−650" {
		t.Errorf("Neg=%q", got)
	}
}

func TestParse(t *testing.T) {
	tests := []struct {
		in   string
		want int64
		ok   bool
	}{
		{"1 250,50", 125050, true},
		{"1250.5", 125050, true},
		{"6 380", 638000, true},
		{"6 380", 638000, true},
		{"320", 32000, true},
		{",5", 50, true},
		{"0", 0, true},
		{"14 сом.", 1400, true},
		{"", 0, false},
		{"   ", 0, false},
		{"abc", 0, false},
		{"1,234", 0, false},
		{"-5", 0, false},
		{"1,", 0, false},
		{"1,2,3", 0, false},
		{"9999999999999", 0, false},
	}
	for _, tt := range tests {
		got, err := Parse(tt.in)
		if (err == nil) != tt.ok || (tt.ok && got != tt.want) {
			t.Errorf("Parse(%q)=%d,%v want %d ok=%v", tt.in, got, err, tt.want, tt.ok)
		}
	}
}

func TestInputRoundTrip(t *testing.T) {
	for _, v := range []int64{0, 5, 100, 125050, 638000} {
		got, err := Parse(Input(v))
		if err != nil || got != v {
			t.Errorf("roundtrip %d -> %q -> %d %v", v, Input(v), got, err)
		}
	}
}

func TestMulti(t *testing.T) {
	m := Multi{}
	if m.Format() != sp("0 сом.") || !m.IsZero() {
		t.Errorf("empty multi=%q", m.Format())
	}
	m.Add(USD, 50000)
	m.Add(TJS, 1000000)
	if got := m.Format(); got != sp("10 000 сом.")+" и "+sp("500 $") {
		t.Errorf("multi=%q", got)
	}
	m.Add(USD, -50000)
	if got := m.Format(); got != sp("10 000 сом.") {
		t.Errorf("multi after zeroing usd=%q", got)
	}
	s := Multi{TJS: 30000, USD: 2000}
	if got := s.Signed(); got != sp("+300 сом.")+" и "+sp("+20 $") {
		t.Errorf("signed multi=%q", got)
	}
}
