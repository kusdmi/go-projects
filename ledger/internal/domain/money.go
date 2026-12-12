package domain

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// MaxAmount — наибольшая сумма в копейках, которая помещается в NUMERIC(14,2).
const MaxAmount int64 = 99_999_999_999_999

var ErrInvalidAmount = errors.New("invalid amount")

// ParseAmount переводит сумму вида "1250.50" в копейки.
// После точки допускается не больше двух знаков, экспонента не поддерживается.
func ParseAmount(s string) (int64, error) {
	num := strings.TrimSpace(s)
	negative := strings.HasPrefix(num, "-")
	num = strings.TrimPrefix(num, "-")

	whole, frac, hasDot := strings.Cut(num, ".")
	if whole == "" || (hasDot && frac == "") || len(frac) > 2 || !isDigits(whole) || !isDigits(frac) {
		return 0, fmt.Errorf("%w %q: expected a number with at most 2 decimal places", ErrInvalidAmount, s)
	}

	rubles, err := strconv.ParseInt(whole, 10, 64)
	if err != nil || rubles > MaxAmount/100 {
		return 0, fmt.Errorf("%w %q: too large", ErrInvalidAmount, s)
	}
	frac += strings.Repeat("0", 2-len(frac))
	kopecks, _ := strconv.ParseInt(frac, 10, 64)

	amount := rubles*100 + kopecks
	if negative {
		amount = -amount
	}
	return amount, nil
}

// FormatAmount переводит копейки в строку с двумя знаками после точки: 125050 -> "1250.50".
func FormatAmount(amount int64) string {
	sign := ""
	if amount < 0 {
		sign = "-"
		amount = -amount
	}
	return fmt.Sprintf("%s%d.%02d", sign, amount/100, amount%100)
}

func isDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
