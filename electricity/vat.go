package electricity

import (
	"math"
	"time"
)

// vatRules, oldest first. Add a rule when the tax changes; never edit one that is there, or the bill of an
// old month would come out differently. Bills already saved in MeterReadings keep their amount either way.
var vatRules = []struct {
	from  string  // the first day it counts, by the day the meter was read
	above float64 // only the price of the units above this is taxed, never the minimum fee
	rate  float64
}{
	{"2026-07-17", 50, 0.05},  // 1 Shrawan 2083, budget of 2083/84
	{"2026-12-16", 150, 0.01}, // 1 Poush 2083
}

// CalculateBillOn is CalculateExactBill with the VAT of the day the meter was read.
func CalculateBillOn(readOn time.Time, amps int, totalUnits float64, slabs []Slab) BillReport {
	bill := CalculateExactBill(amps, totalUnits, slabs)
	above, rate := 0.0, 0.0
	for _, r := range vatRules {
		if readOn.Format(time.DateOnly) >= r.from {
			above, rate = r.above, r.rate
		}
	}
	if rate > 0 && totalUnits > above {
		taxed := bill.EnergyCharge - CalculateExactBill(amps, above, slabs).EnergyCharge
		bill.VAT = math.Round(taxed*rate*100) / 100
		bill.TotalAmount += bill.VAT
	}
	return bill
}
