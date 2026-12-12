package handler

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// maxAmount — наибольшая сумма в копейках, которая помещается в NUMERIC(14,2) в базе Ledger.
const maxAmount int64 = 99_999_999_999_999

// parseAmount переводит сумму вида "1250.50" в копейки.
// После точки допускается не больше двух знаков, экспонента не поддерживается.
func parseAmount(s string) (int64, error) {
	num := strings.TrimSpace(s)
	negative := strings.HasPrefix(num, "-")
	num = strings.TrimPrefix(num, "-")

	whole, frac, hasDot := strings.Cut(num, ".")
	if whole == "" || (hasDot && frac == "") || len(frac) > 2 || !isDigits(whole) || !isDigits(frac) {
		return 0, fmt.Errorf("invalid amount %q: expected a number with at most 2 decimal places", s)
	}

	rubles, err := strconv.ParseInt(whole, 10, 64)
	if err != nil || rubles > maxAmount/100 {
		return 0, fmt.Errorf("invalid amount %q: too large", s)
	}
	frac += strings.Repeat("0", 2-len(frac))
	kopecks, _ := strconv.ParseInt(frac, 10, 64)

	amount := rubles*100 + kopecks
	if negative {
		amount = -amount
	}
	return amount, nil
}

// amountJSON переводит копейки в число с двумя знаками после точки: 125050 -> 1250.50.
func amountJSON(amount int64) json.Number {
	sign := ""
	if amount < 0 {
		sign = "-"
		amount = -amount
	}
	return json.Number(fmt.Sprintf("%s%d.%02d", sign, amount/100, amount%100))
}

func isDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
