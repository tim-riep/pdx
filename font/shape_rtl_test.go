package font

import "testing"

func TestRightToLeft(t *testing.T) {
	for _, r := range "אبܐހߊࠀﬡﷲﺍ𐤀𞤀\u200f\u202e\u2067" {
		if !RightToLeft(r) {
			t.Errorf("U+%04X is from right to left", r)
		}
	}
	for _, r := range "aéßжΩ€ﬁ漢ऄ1\u200e\u200d\ufeff😀" {
		if RightToLeft(r) {
			t.Errorf("U+%04X is from left to right", r)
		}
	}
}
