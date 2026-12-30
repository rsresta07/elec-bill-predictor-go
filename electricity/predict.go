package electricity

import (
	"math"
	"sort"
	"time"
)

// The same forecast as the phone app: electricity-bill-app/src/core/forecast.ts, explained in its
// docs/forecast.md. Several simple methods each make a guess, and each counts for as much as it has been
// right about the past bills. Everything is in units per DAY, so a late reading does not look like using
// more. Change both together; testdata/forecast-cases.json holds the app's answers.

// Period is what was used between two readings.
type Period struct {
	Start, End time.Time
	Units      float64
}

// Prediction is the guess for the next bill. Pointers are nil while there is too little to say.
type Prediction struct {
	Units     float64  `json:"units"`
	Low       float64  `json:"low"` // about 8 of 10 bills should land between Low and High
	High      float64  `json:"high"`
	Days      int      `json:"days"` // the next bill is expected to cover
	Recent    float64  `json:"recent"`
	Usual     float64  `json:"usual"`
	LastYear  *float64 `json:"last_year"`
	Direction *string  `json:"direction"` // "up", "down" or "stable": the last bill against the usual one
	Missed    *float64 `json:"missed"`    // how far off past guesses were on average, in percent
}

type day struct{ units, days, ago float64 }

func (d day) rate() float64 { return d.units / d.days }

const (
	spike   = 1.8 // times the usual: more than this is taken for a one-off
	year    = 365.25
	tested  = 12 // past bills each method is judged on
	doubt   = 3  // counts as this many average misses before a method has proved itself
	power   = 3  // how strongly the better methods are preferred
	longest = 36 // bills looked at
)

func mean(v []float64) float64 { return CalculateSMA(v) }

func median(v []float64) float64 {
	s := append([]float64(nil), v...)
	sort.Float64s(s)
	m := len(s) / 2
	if len(s)%2 == 1 {
		return s[m]
	}
	return (s[m-1] + s[m]) / 2
}

func last[T any](v []T, n int) []T { return v[max(0, len(v)-n):] }

func plainRates(past []day) []float64 {
	out := make([]float64, len(past))
	for i, d := range past {
		out[i] = d.rate()
	}
	return out
}

// rates cuts one-off spikes.
func rates(past []day) []float64 {
	all := plainRates(past)
	limit := median(all) * spike
	if len(all) < 3 || limit <= 0 {
		return all
	}
	for i := range all {
		all[i] = math.Min(all[i], limit)
	}
	return all
}

// fading: each older bill counts keep times as much as the one after it.
func fading(v []float64, keep float64) float64 {
	var total, weights float64
	for i, r := range v {
		w := math.Pow(keep, float64(len(v)-1-i))
		total += r * w
		weights += w
	}
	return total / weights
}

// yearBefore finds the bill of about a year before the next one, or -1. ahead: days from the last reading
// to the middle of the next bill.
func yearBefore(past []day, ahead float64) int {
	best, nearest := -1, 25.0
	for i, d := range past {
		if off := math.Abs(d.ago + d.days/2 + ahead - year); off <= nearest {
			best, nearest = i, off
		}
	}
	return best
}

// Each method gives units per day, and false when it has nothing to go by.
var methods = []func(past []day, ahead float64) (float64, bool){
	func(p []day, _ float64) (float64, bool) { return fading(rates(p), 0.5), true },
	func(p []day, _ float64) (float64, bool) { return fading(rates(p), 0.7), true },
	func(p []day, _ float64) (float64, bool) { return median(plainRates(last(p, 6))), true },
	lastYear,
	func(p []day, ahead float64) (float64, bool) { // last year, moved by how use has changed since
		i := yearBefore(p, ahead)
		if i <= 0 {
			return 0, false
		}
		n := min(3, i)
		then := mean(plainRates(p[i-n : i]))
		if then <= 0 {
			return 0, false
		}
		now := mean(last(rates(last(p, 6)), n))
		return p[i].rate() * math.Min(2, math.Max(0.5, now/then)), true
	},
}

func lastYear(p []day, ahead float64) (float64, bool) {
	i := yearBefore(p, ahead)
	if i < 0 {
		return 0, false
	}
	return p[i].rate(), true
}

type guess struct {
	rate float64
	ok   bool
}

func ask(past []day, ahead float64) []guess {
	out := make([]guess, len(methods))
	for m, method := range methods {
		out[m].rate, out[m].ok = method(past, ahead)
	}
	return out
}

// replay tells for each past bill what every method would have said, knowing only the bills before it.
func replay(all []day) [][]guess {
	out := make([][]guess, len(all))
	for t := 2; t < len(all); t++ {
		before := make([]day, t)
		for i, d := range all[:t] {
			d.ago -= all[t].ago + all[t].days
			before[i] = d
		}
		out[t] = ask(before, all[t].days/2)
	}
	return out
}

// combine weighs the guesses by how far off each method was before bill t.
func combine(all []day, said [][]guess, t int, guesses []guess) float64 {
	level := mean(plainRates(all[max(0, t-6):t]))
	misses := make([][]float64, len(methods))
	for m := range methods {
		for i := max(2, t-tested); i < t; i++ {
			if g := said[i][m]; g.ok {
				misses[m] = append(misses[m], math.Abs(g.rate-all[i].rate()))
			}
		}
	}
	typical := level * 0.15
	if len(misses[1]) > 0 {
		typical = mean(misses[1])
	}
	var total, weights float64
	for m, g := range guesses {
		if !g.ok {
			continue
		}
		n := float64(len(misses[m]))
		miss := (mean(misses[m])*n + doubt*typical) / (n + doubt)
		w := math.Pow(miss+level*0.02+1e-9, -power)
		total += w * g.rate
		weights += w
	}
	return total / weights
}

func daysBetween(from, to time.Time) float64 { return math.Round(to.Sub(from).Hours() / 24) }

// Predict guesses the next bill. Periods are oldest first; nil when there are none.
func Predict(periods []Period) *Prediction {
	if len(periods) == 0 {
		return nil
	}
	end := periods[len(periods)-1].End
	var all []day
	for _, p := range last(periods, longest) {
		all = append(all, day{p.Units, math.Max(1, daysBetween(p.Start, p.End)), daysBetween(p.End, end)})
	}
	var lengths []float64
	for _, d := range last(all, 6) {
		lengths = append(lengths, d.days)
	}
	days := math.Round(median(lengths))
	ahead := days / 2
	said := replay(all)
	now := ask(all, ahead)
	perDay := combine(all, said, len(all), now)

	var misses []float64 // share of the guess
	for t := max(3, len(all)-tested); t < len(all); t++ {
		if g := combine(all, said, t, said[t]); g > 0 {
			misses = append(misses, math.Abs(all[t].rate()-g)/g)
		}
	}
	// Until enough is known, as if three more bills had been a fifth off.
	squares := 3 * 0.2 * 0.2
	for _, m := range misses {
		squares += m * m
	}
	spread := math.Sqrt(squares/float64(len(misses)+3)) * 1.45

	out := &Prediction{
		Units:  math.Round(perDay * days),
		Low:    math.Round(perDay * days * math.Max(0, 1-spread)),
		High:   math.Round(perDay * days * (1 + spread)),
		Days:   int(days),
		Recent: math.Round(now[0].rate * days),
		Usual:  math.Round(now[2].rate * days),
	}
	if now[3].ok {
		v := math.Round(now[3].rate * days)
		out.LastYear = &v
	}
	if n := len(all); n > 1 {
		earlier := median(plainRates(last(all[:n-1], 6)))
		direction := "stable"
		if r := all[n-1].rate(); r > earlier*1.1 {
			direction = "up"
		} else if r < earlier*0.9 {
			direction = "down"
		}
		out.Direction = &direction
	}
	if len(misses) >= 3 {
		v := math.Round(100 * mean(misses))
		out.Missed = &v
	}
	return out
}
