package electricity

import (
	"math"
	"testing"
)

// The 5A and 15A rows of db/seed.sql.
var slabs5A = []Slab{
	{Start: 0, End: 20, MinFee: 30, Rate: 0},
	{Start: 21, End: 30, MinFee: 50, Rate: 6.5},
	{Start: 31, End: 50, MinFee: 50, Rate: 8},
	{Start: 51, End: 100, MinFee: 75, Rate: 9.5},
	{Start: 101, End: 250, MinFee: 100, Rate: 9.5},
	{Start: 251, End: 0, MinFee: 150, Rate: 11},
}
var slabs15A = []Slab{
	{Start: 0, End: 20, MinFee: 50, Rate: 4},
	{Start: 21, End: 30, MinFee: 75, Rate: 6.5},
}

func TestEveryUnitIsChargedOnce(t *testing.T) {
	cases := []struct {
		amps         int
		units, total float64
		slabs        []Slab
	}{
		{5, 0, 0, slabs5A},
		{5, 20, 30, slabs5A},                        // free up to 20
		{5, 20.5, 60 + 3.25 + 50, slabs5A},          // a part of a unit already reaches the next slab
		{5, 21, 60 + 6.5 + 50, slabs5A},             // then the first 20 cost Rs. 3
		{5, 100, 60 + 65 + 160 + 475 + 75, slabs5A}, // was 811, with only 97 units charged
		{5, 250, 60 + 65 + 160 + 475 + 1425 + 100, slabs5A},
		{5, 300, 60 + 65 + 160 + 475 + 1425 + 550 + 150, slabs5A},
		{15, 30, 80 + 65 + 75, slabs15A},
	}
	for _, c := range cases {
		got := CalculateExactBill(c.amps, c.units, c.slabs).TotalAmount
		if math.Abs(got-c.total) > 1e-9 {
			t.Errorf("%dA, %v units: got %v, want %v", c.amps, c.units, got, c.total)
		}
	}
}
