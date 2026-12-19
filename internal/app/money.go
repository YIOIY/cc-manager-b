package app

import (
	"fmt"
	"math"
)

// fenToUsdCents converts RMB fen to US cents at the platform's fixed rate
// (RMB per dollar). Storage stays in fen; API responses use cents / usd text.
func fenToUsdCents(fen int64, rate float64) int64 {
	if rate <= 0 || math.IsNaN(rate) || math.IsInf(rate, 0) {
		return 0
	}
	return int64(math.Round(float64(fen) / rate))
}

// usdCentsSQL is fenToUsdCents as a SQL expression, rounded per row so a SUM
// over it equals summing fenToUsdCents row by row in Go. SQLite's round()
// also rounds half away from zero; a NULL rate yields NULL, which SUM skips.
func usdCentsSQL(fen, rate string) string {
	return `CASE WHEN ` + rate + `>0 THEN CAST(ROUND(` + fen + `*1.0/` + rate + `) AS INTEGER) ELSE 0 END`
}

// yuanText formats an integer amount with two decimal places (fen or cents).
func yuanText(amount int64) string {
	if amount < 0 {
		return "-" + yuanText(-amount)
	}
	return fmt.Sprintf("%d.%02d", amount/100, amount%100)
}

func usdText(cents int64) string { return yuanText(cents) }

// costUSDFields is the API money shape: display string plus integer cents.
func costUSDFields(fen int64, rate float64) (cents int64, text string) {
	cents = fenToUsdCents(fen, rate)
	return cents, usdText(cents)
}
