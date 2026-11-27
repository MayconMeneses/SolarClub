package commercial

import "testing"

func TestLineTotalRoundsHalfUp(t *testing.T) {
	cases := []struct {
		q     string
		price int64
		want  int64
	}{
		{"1", 199, 199},
		{"2.5", 199, 498}, // 497,5 → 498
		{"0.001", 499, 0}, // 0,499 → 0
		{"0.001", 500, 1}, // 0,5 → 1
		{"8.000", 450000, 3600000},
	}
	for _, c := range cases {
		got, ok := lineTotal(c.q, c.price)
		if !ok || got != c.want {
			t.Errorf("lineTotal(%s, %d) = %d %v, esperava %d", c.q, c.price, got, ok, c.want)
		}
	}
	if _, ok := lineTotal("99999999999.999", 100000000000); ok {
		t.Error("estouro de int64 aceito")
	}
	if _, ok := lineTotal("0", 100); ok {
		t.Error("quantidade zero aceita")
	}
}
