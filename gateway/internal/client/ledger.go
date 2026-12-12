// Package client — обёртки над gRPC-клиентами сервисов, которые вызывает Gateway.
package client

import (
	"context"
	"fmt"
	"time"

	"google.golang.org/grpc"

	ledgerv1 "example.com/finance/api/gen/ledger/v1"
)

// Transaction — трата в том виде, в котором её отдаёт Ledger: Amount в копейках, Date — YYYY-MM-DD.
type Transaction struct {
	ID          int64
	Amount      int64
	Category    string
	Description string
	Date        string
	CreatedAt   time.Time
}

// Budget — месячный лимит по категории, Limit в копейках.
type Budget struct {
	Category string
	Limit    int64
}

// TransactionFilter — необязательные фильтры списка транзакций, пустое поле — без ограничения.
type TransactionFilter struct {
	From     string
	To       string
	Category string
}

// CategorySummary — траты по категории за период. Limit и Percent заполнены, если HasBudget.
type CategorySummary struct {
	Category  string
	Spent     int64
	HasBudget bool
	Limit     int64
	Percent   float64
}

// Report — сводка трат за период, суммы в копейках. Limit категорий — лимит на весь период
// (месячный лимит × Months).
type Report struct {
	From       string
	To         string
	Months     int
	Categories []CategorySummary
	Total      int64
}

// ImportResult — итог импорта CSV: сколько строк с данными в файле, сколько сохранено и ошибки по строкам.
type ImportResult struct {
	Total    int
	Imported int
	Failed   int
	Errors   []ImportError
}

// ImportError — несохранённая строка CSV. Line считается с 1, заголовок — строка 1.
type ImportError struct {
	Line    int
	Message string
}

// Ledger вызывает LedgerService. Ошибки возвращаются без обёртки,
// чтобы gRPC-статус дошёл до httperr как есть.
type Ledger struct {
	conn *grpc.ClientConn
	api  ledgerv1.LedgerServiceClient
}

// NewLedger создаёт клиент. Соединение устанавливается лениво, при первом вызове,
// поэтому Gateway стартует, даже если Ledger ещё не поднялся. timeout ограничивает каждый вызов.
func NewLedger(addr string, timeout time.Duration) (*Ledger, error) {
	conn, err := newConn(addr, timeout)
	if err != nil {
		return nil, fmt.Errorf("create ledger client: %w", err)
	}
	return &Ledger{conn: conn, api: ledgerv1.NewLedgerServiceClient(conn)}, nil
}

func (l *Ledger) Close() error {
	return l.conn.Close()
}

func (l *Ledger) CreateTransaction(ctx context.Context, userID int64, tx Transaction) (Transaction, error) {
	resp, err := l.api.CreateTransaction(ctx, &ledgerv1.CreateTransactionRequest{
		UserId:      userID,
		Amount:      tx.Amount,
		Category:    tx.Category,
		Description: tx.Description,
		Date:        tx.Date,
	})
	if err != nil {
		return Transaction{}, err
	}
	return transactionFromProto(resp.GetTransaction()), nil
}

func (l *Ledger) ListTransactions(ctx context.Context, userID int64, f TransactionFilter) ([]Transaction, error) {
	resp, err := l.api.ListTransactions(ctx, &ledgerv1.ListTransactionsRequest{
		UserId:   userID,
		From:     f.From,
		To:       f.To,
		Category: f.Category,
	})
	if err != nil {
		return nil, err
	}

	txs := make([]Transaction, 0, len(resp.GetTransactions()))
	for _, tx := range resp.GetTransactions() {
		txs = append(txs, transactionFromProto(tx))
	}
	return txs, nil
}

func (l *Ledger) SetBudget(ctx context.Context, userID int64, b Budget) (Budget, error) {
	resp, err := l.api.SetBudget(ctx, &ledgerv1.SetBudgetRequest{
		UserId:   userID,
		Category: b.Category,
		Limit:    b.Limit,
	})
	if err != nil {
		return Budget{}, err
	}
	return budgetFromProto(resp.GetBudget()), nil
}

func (l *Ledger) ListBudgets(ctx context.Context, userID int64) ([]Budget, error) {
	resp, err := l.api.ListBudgets(ctx, &ledgerv1.ListBudgetsRequest{UserId: userID})
	if err != nil {
		return nil, err
	}

	budgets := make([]Budget, 0, len(resp.GetBudgets()))
	for _, b := range resp.GetBudgets() {
		budgets = append(budgets, budgetFromProto(b))
	}
	return budgets, nil
}

func (l *Ledger) GetReportSummary(ctx context.Context, userID int64, from, to string) (Report, error) {
	resp, err := l.api.GetReportSummary(ctx, &ledgerv1.GetReportSummaryRequest{UserId: userID, From: from, To: to})
	if err != nil {
		return Report{}, err
	}

	report := Report{
		From:       resp.GetFrom(),
		To:         resp.GetTo(),
		Months:     int(resp.GetMonths()),
		Total:      resp.GetTotal(),
		Categories: make([]CategorySummary, 0, len(resp.GetCategories())),
	}
	for _, c := range resp.GetCategories() {
		report.Categories = append(report.Categories, CategorySummary{
			Category:  c.GetCategory(),
			Spent:     c.GetSpent(),
			HasBudget: c.GetHasBudget(),
			Limit:     c.GetLimit(),
			Percent:   c.GetPercent(),
		})
	}
	return report, nil
}

// ExportTransactions возвращает транзакции за период в CSV.
func (l *Ledger) ExportTransactions(ctx context.Context, userID int64, from, to string) ([]byte, error) {
	resp, err := l.api.ExportTransactions(ctx, &ledgerv1.ExportTransactionsRequest{UserId: userID, From: from, To: to})
	if err != nil {
		return nil, err
	}
	return resp.GetCsv(), nil
}

// ImportTransactions передаёт CSV в Ledger. Ошибки отдельных строк приходят в ImportResult.
func (l *Ledger) ImportTransactions(ctx context.Context, userID int64, data []byte) (ImportResult, error) {
	resp, err := l.api.ImportTransactions(ctx, &ledgerv1.ImportTransactionsRequest{UserId: userID, Csv: data})
	if err != nil {
		return ImportResult{}, err
	}

	res := ImportResult{
		Total:    int(resp.GetTotal()),
		Imported: int(resp.GetImported()),
		Failed:   int(resp.GetFailed()),
		Errors:   make([]ImportError, 0, len(resp.GetErrors())),
	}
	for _, e := range resp.GetErrors() {
		res.Errors = append(res.Errors, ImportError{Line: int(e.GetLine()), Message: e.GetError()})
	}
	return res, nil
}

func transactionFromProto(tx *ledgerv1.Transaction) Transaction {
	return Transaction{
		ID:          tx.GetId(),
		Amount:      tx.GetAmount(),
		Category:    tx.GetCategory(),
		Description: tx.GetDescription(),
		Date:        tx.GetDate(),
		CreatedAt:   tx.GetCreatedAt().AsTime(),
	}
}

func budgetFromProto(b *ledgerv1.Budget) Budget {
	return Budget{Category: b.GetCategory(), Limit: b.GetLimit()}
}
