package handler

import (
	"encoding/json"
	"errors"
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

func isDate(s string) bool {
	_, err := time.Parse(time.DateOnly, s)
	return err == nil
}
