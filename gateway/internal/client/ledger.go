// Package client — обёртки над gRPC-клиентами сервисов, которые вызывает Gateway.
package client

import (
	"context"
	"fmt"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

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

// Ledger вызывает LedgerService. Ошибки возвращаются без обёртки,
// чтобы gRPC-статус дошёл до httperr как есть.
type Ledger struct {
	conn *grpc.ClientConn
	api  ledgerv1.LedgerServiceClient
}

// NewLedger создаёт клиент. Соединение устанавливается лениво, при первом вызове,
// поэтому Gateway стартует, даже если Ledger ещё не поднялся. timeout ограничивает каждый вызов.
func NewLedger(addr string, timeout time.Duration) (*Ledger, error) {
	conn, err := grpc.NewClient(addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithUnaryInterceptor(timeoutInterceptor(timeout)),
	)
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

func (l *Ledger) ListTransactions(ctx context.Context, userID int64) ([]Transaction, error) {
	resp, err := l.api.ListTransactions(ctx, &ledgerv1.ListTransactionsRequest{UserId: userID})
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

// GetReportSummary возвращает траты по категориям за период в копейках.
func (l *Ledger) GetReportSummary(ctx context.Context, userID int64, from, to string) (map[string]int64, error) {
	resp, err := l.api.GetReportSummary(ctx, &ledgerv1.GetReportSummaryRequest{UserId: userID, From: from, To: to})
	if err != nil {
		return nil, err
	}
	return resp.GetSpentByCategory(), nil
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
