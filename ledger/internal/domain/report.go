package domain

import (
	"math"
	"sort"
	"time"
)

// CategorySummary — траты по категории за период. Limit и Percent заполнены,
// только если у категории есть бюджет. Limit — лимит на весь период: месячный лимит,
// умноженный на число календарных месяцев, которые затрагивает период.
type CategorySummary struct {
	Category string
	Spent    int64
	Limit    int64
	Percent  float64
}

func (c CategorySummary) HasBudget() bool {
	return c.Limit > 0
}

// Report — сводка трат за период [From, To]. Суммы в копейках.
// Months — сколько календарных месяцев затрагивает период.
type Report struct {
	From       string
	To         string
	Months     int
	Categories []CategorySummary
	Total      int64
}

// ValidatePeriod проверяет, что обе даты заданы в формате YYYY-MM-DD и from не позже to.
func ValidatePeriod(from, to string) error {
	if from == "" || to == "" {
		return invalid("from and to are required")
	}
	start, err := time.Parse(time.DateOnly, from)
	if err != nil {
		return invalid("from must be in YYYY-MM-DD format")
	}
	end, err := time.Parse(time.DateOnly, to)
	if err != nil {
		return invalid("to must be in YYYY-MM-DD format")
	}
	if start.After(end) {
		return invalid("from must not be after to")
	}
	return nil
}

// BuildReport собирает отчёт из трат по категориям и бюджетов пользователя за период,
// который уже прошёл ValidatePeriod. Категории с бюджетом попадают в отчёт, даже если
// трат по ним не было. Лимит категории умножается на число календарных месяцев периода
// (январь–февраль — два лимита), процент считается от него и округляется до сотых.
func BuildReport(from, to string, spent map[string]int64, budgets []Budget) Report {
	months := MonthsInPeriod(from, to)
	byCategory := make(map[string]*CategorySummary, len(spent)+len(budgets))
	for category, amount := range spent {
		byCategory[category] = &CategorySummary{Category: category, Spent: amount}
	}
	for _, b := range budgets {
		c, ok := byCategory[b.Category]
		if !ok {
			c = &CategorySummary{Category: b.Category}
			byCategory[b.Category] = c
		}
		c.Limit = b.Limit * int64(months)
	}

	report := Report{From: from, To: to, Months: months, Categories: make([]CategorySummary, 0, len(byCategory))}
	for _, c := range byCategory {
		if c.HasBudget() {
			c.Percent = percent(c.Spent, c.Limit)
		}
		report.Total += c.Spent
		report.Categories = append(report.Categories, *c)
	}
	sort.Slice(report.Categories, func(i, j int) bool {
		return report.Categories[i].Category < report.Categories[j].Category
	})
	return report
}

// MonthsInPeriod возвращает число календарных месяцев, которые затрагивает период [from, to]:
// 2025-01-31..2025-02-01 — два месяца. Для некорректного периода возвращает 1.
func MonthsInPeriod(from, to string) int {
	start, err1 := time.Parse(time.DateOnly, from)
	end, err2 := time.Parse(time.DateOnly, to)
	if err1 != nil || err2 != nil || start.After(end) {
		return 1
	}
	return (end.Year()-start.Year())*12 + int(end.Month()) - int(start.Month()) + 1
}

func percent(part, whole int64) float64 {
	return math.Round(float64(part)*10000/float64(whole)) / 100
}
