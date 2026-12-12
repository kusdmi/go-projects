package handler

import (
	"encoding/json"

	"example.com/finance/ledger"
)

// Суммы в API — числа с не более чем двумя знаками после точки (1250.50).
// json.Number не даёт потерять точность на float64, внутри суммы хранятся в копейках.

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
}

type CreateBudgetRequest struct {
	Category string      `json:"category"`
	Limit    json.Number `json:"limit"`
}

type BudgetResponse struct {
	Category string      `json:"category"`
	Limit    json.Number `json:"limit"`
}

func (r CreateTransactionRequest) ToDomain() (ledger.Transaction, error) {
	amount, err := ledger.ParseAmount(r.Amount.String())
	if err != nil {
		return ledger.Transaction{}, err
	}
	return ledger.Transaction{
		Amount:      amount,
		Category:    r.Category,
		Description: r.Description,
		Date:        r.Date,
	}, nil
}

func FromDomainTransaction(tx ledger.Transaction) TransactionResponse {
	return TransactionResponse{
		ID:          tx.ID,
		Amount:      amountJSON(tx.Amount),
		Category:    tx.Category,
		Description: tx.Description,
		Date:        tx.Date,
	}
}

func (r CreateBudgetRequest) ToDomain() (ledger.Budget, error) {
	limit, err := ledger.ParseAmount(r.Limit.String())
	if err != nil {
		return ledger.Budget{}, err
	}
	return ledger.Budget{Category: r.Category, Limit: limit}, nil
}

func FromDomainBudget(b ledger.Budget) BudgetResponse {
	return BudgetResponse{Category: b.Category, Limit: amountJSON(b.Limit)}
}

func amountJSON(amount int64) json.Number {
	return json.Number(ledger.FormatAmount(amount))
}
