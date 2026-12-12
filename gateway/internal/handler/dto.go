package handler

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"example.com/finance/gateway/internal/client"
)

// Суммы в API — числа с не более чем двумя знаками после точки (1250.50).
// json.Number не даёт потерять точность на float64, в Ledger суммы уходят в копейках.

type CreateTransactionRequest struct {
	Amount      json.Number `json:"amount"`
	Category    string      `json:"category"`
	Description string      `json:"description"`
	Date        string      `json:"date"`
}

type TransactionResponse struct {
	ID          int64       `json:"id"`
	Amount      json.Number `json:"amount"`
	Category    string      `json:"category"`
	Description string      `json:"description"`
	Date        string      `json:"date"`
	CreatedAt   time.Time   `json:"created_at"`
}

type CreateBudgetRequest struct {
	Category string      `json:"category"`
	Limit    json.Number `json:"limit"`
}

type BudgetResponse struct {
	Category string      `json:"category"`
	Limit    json.Number `json:"limit"`
}

// toClient проверяет формат полей. Бизнес-правила (нормализация категории, лимиты)
// проверяет Ledger.
func (r CreateTransactionRequest) toClient() (client.Transaction, error) {
	amount, err := parseAmount(r.Amount.String())
	if err != nil {
		return client.Transaction{}, err
	}
	if amount <= 0 {
		return client.Transaction{}, errors.New("amount must be positive")
	}
	if strings.TrimSpace(r.Category) == "" {
		return client.Transaction{}, errors.New("category is required")
	}
	if !isDate(r.Date) {
		return client.Transaction{}, errors.New("date must be in YYYY-MM-DD format")
	}
	return client.Transaction{
		Amount:      amount,
		Category:    r.Category,
		Description: r.Description,
		Date:        r.Date,
	}, nil
}

func newTransactionResponse(tx client.Transaction) TransactionResponse {
	return TransactionResponse{
		ID:          tx.ID,
		Amount:      amountJSON(tx.Amount),
		Category:    tx.Category,
		Description: tx.Description,
		Date:        tx.Date,
		CreatedAt:   tx.CreatedAt,
	}
}

func (r CreateBudgetRequest) toClient() (client.Budget, error) {
	limit, err := parseAmount(r.Limit.String())
	if err != nil {
		return client.Budget{}, err
	}
	if limit <= 0 {
		return client.Budget{}, errors.New("limit must be positive")
	}
	if strings.TrimSpace(r.Category) == "" {
		return client.Budget{}, errors.New("category is required")
	}
	return client.Budget{Category: r.Category, Limit: limit}, nil
}

func newBudgetResponse(b client.Budget) BudgetResponse {
	return BudgetResponse{Category: b.Category, Limit: amountJSON(b.Limit)}
}

// ReportResponse — сводка за период. limit — месячный лимит × months (число календарных
// месяцев периода). Для категорий без бюджета limit и percent не выводятся.
type ReportResponse struct {
	From       string                    `json:"from"`
	To         string                    `json:"to"`
	Months     int                       `json:"months"`
	Categories []CategorySummaryResponse `json:"categories"`
	Total      json.Number               `json:"total"`
}

type CategorySummaryResponse struct {
	Category string      `json:"category"`
	Spent    json.Number `json:"spent"`
	Limit    json.Number `json:"limit,omitempty"`
	Percent  json.Number `json:"percent,omitempty"`
}

func newReportResponse(r client.Report) ReportResponse {
	res := ReportResponse{
		From:       r.From,
		To:         r.To,
		Months:     r.Months,
		Total:      amountJSON(r.Total),
		Categories: make([]CategorySummaryResponse, 0, len(r.Categories)),
	}
	for _, c := range r.Categories {
		item := CategorySummaryResponse{Category: c.Category, Spent: amountJSON(c.Spent)}
		if c.HasBudget {
			item.Limit = amountJSON(c.Limit)
			item.Percent = json.Number(strconv.FormatFloat(c.Percent, 'f', 2, 64))
		}
		res.Categories = append(res.Categories, item)
	}
	return res
}

// ImportResponse — отчёт об импорте CSV. errors — строки, которые не сохранены, всегда массив.
type ImportResponse struct {
	Total    int                   `json:"total"`
	Imported int                   `json:"imported"`
	Failed   int                   `json:"failed"`
	Errors   []ImportErrorResponse `json:"errors"`
}

type ImportErrorResponse struct {
	Line  int    `json:"line"`
	Error string `json:"error"`
}

func newImportResponse(r client.ImportResult) ImportResponse {
	res := ImportResponse{
		Total:    r.Total,
		Imported: r.Imported,
		Failed:   r.Failed,
		Errors:   make([]ImportErrorResponse, 0, len(r.Errors)),
	}
	for _, e := range r.Errors {
		res.Errors = append(res.Errors, ImportErrorResponse{Line: e.Line, Error: e.Message})
	}
	return res
}

// CredentialsRequest — тело регистрации и входа. Формат email и длину пароля проверяет Auth.
type CredentialsRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (r CredentialsRequest) validate() error {
	if strings.TrimSpace(r.Email) == "" {
		return errors.New("email is required")
	}
	if r.Password == "" {
		return errors.New("password is required")
	}
	return nil
}

type UserResponse struct {
	ID        int64     `json:"id"`
	Email     string    `json:"email"`
	CreatedAt time.Time `json:"created_at"`
}

type TokenResponse struct {
	Token string `json:"token"`
}

func isDate(s string) bool {
	_, err := time.Parse(time.DateOnly, s)
	return err == nil
}
