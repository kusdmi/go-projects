package domain

import "strings"

// NormalizeCategory приводит категорию к одному виду, чтобы "Food " и "food" считались одной категорией.
func NormalizeCategory(category string) string {
	return strings.ToLower(strings.TrimSpace(category))
}
