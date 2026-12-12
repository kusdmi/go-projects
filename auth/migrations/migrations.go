// Package migrations встраивает SQL-миграции Auth в бинарник.
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
