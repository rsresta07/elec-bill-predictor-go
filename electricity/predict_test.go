package electricity

import (
	"encoding/json"
	"math"
	"os"
	"reflect"
	"testing"
	"time"
)

// Every row of db/seed.sql, by capacity.
func seedSlabs(amps int) []Slab {
	first := map[int]float64{5: 0, 15: 4, 30: 5, 60: 6}[amps]
	fees := map[int][]float64{5: {30, 50, 50, 75, 100, 150}, 15: {50, 75, 75, 100, 125, 175}, 30: {75, 100, 100, 125, 150, 200}, 60: {125, 125, 125, 150, 200, 250}}[amps]
	slabs := []Slab{{Start: 0, End: 20, Rate: first}, {Start: 21, End: 30, Rate: 6.5}, {Start: 31, End: 50, Rate: 8}, {Start: 51, End: 100, Rate: 9.5}, {Start: 101, End: 250, Rate: 9.5}, {Start: 251, Rate: 11}}
	for i := range slabs {
		slabs[i].MinFee = fees[i]
	}
	return slabs
}

// The phone app and this must give the same answers. The file is made by the app: tests/makeForecastCases.ts.
func TestSameAnswersAsTheApp(t *testing.T) {
	text, err := os.ReadFile("testdata/forecast-cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases struct {
		Forecasts []struct {
			Past []struct {
				Start, End string
				Units      float64
			}
			Want struct {
				Units, Low, High, Recent, Usual float64
				Days                            int
				LastYear, Missed                *float64
				Direction                       *string
			}
		}
		Bills []struct {
			Amps         int
			Date         string
			Units, Total float64
		}
	}
	if err := json.Unmarshal(text, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases.Forecasts) < 40 || len(cases.Bills) < 90 {
		t.Fatal("cases are missing")
	}
	date := func(s string) time.Time {
		d, err := time.Parse(time.DateOnly, s)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	for i, c := range cases.Forecasts {
		var past []Period
		for _, p := range c.Past {
			past = append(past, Period{date(p.Start), date(p.End), p.Units})
		}
		w := c.Want
		want := &Prediction{w.Units, w.Low, w.High, w.Days, w.Recent, w.Usual, w.LastYear, w.Direction, w.Missed}
		if got := Predict(past); !reflect.DeepEqual(got, want) {
			a, _ := json.Marshal(got)
			b, _ := json.Marshal(want)
			t.Errorf("case %d (%d bills):\n got %s\nwant %s", i, len(past), a, b)
		}
	}
	for _, b := range cases.Bills {
		if got := CalculateBillOn(date(b.Date), b.Amps, b.Units, seedSlabs(b.Amps)).TotalAmount; math.Abs(got-b.Total) > 0.006 {
			t.Errorf("%dA, %v units on %s: got %v, want %v", b.Amps, b.Units, b.Date, got, b.Total)
		}
	}
}

func TestPredictWithNothing(t *testing.T) {
	if Predict(nil) != nil {
		t.Error("nothing to learn from should give nothing")
	}
}
