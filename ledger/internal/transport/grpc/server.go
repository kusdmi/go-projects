// Package grpc — gRPC-транспорт Ledger: переводит запросы из proto в вызовы usecase и обратно.
package grpc

import (
	"context"

	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/timestamppb"

	ledgerv1 "example.com/finance/api/gen/ledger/v1"
	"example.com/finance/ledger/internal/domain"
)

// Ledger — операции usecase, которые нужны gRPC-хендлерам.
type Ledger interface {
	AddTransaction(ctx context.Context, tx *domain.Transaction) error
	ListTransactions(ctx context.Context, userID int64, f domain.TransactionFilter) ([]domain.Transaction, error)
	SetBudget(ctx context.Context, b domain.Budget) (domain.Budget, error)
	ListBudgets(ctx context.Context, userID int64) ([]domain.Budget, error)
	GetReportSummary(ctx context.Context, userID int64, from, to string) (domain.Report, error)
	ExportTransactions(ctx context.Context, userID int64, from, to string) ([]byte, error)
	ImportTransactions(ctx context.Context, userID int64, data []byte) (domain.ImportResult, error)
}

// NewServer создаёт gRPC-сервер с зарегистрированным LedgerService.
func NewServer(l Ledger) *grpc.Server {
	srv := grpc.NewServer(grpc.ChainUnaryInterceptor(recoverInterceptor, loggingInterceptor))
	ledgerv1.RegisterLedgerServiceServer(srv, NewHandler(l))
	return srv
}

type Handler struct {
	ledgerv1.UnimplementedLedgerServiceServer
	ledger Ledger
}

func NewHandler(l Ledger) *Handler {
	return &Handler{ledger: l}
}

func (h *Handler) CreateTransaction(ctx context.Context, req *ledgerv1.CreateTransactionRequest) (*ledgerv1.CreateTransactionResponse, error) {
	tx := domain.Transaction{
		UserID:      req.GetUserId(),
		Amount:      req.GetAmount(),
		Category:    req.GetCategory(),
		Description: req.GetDescription(),
		Date:        req.GetDate(),
	}
	if err := h.ledger.AddTransaction(ctx, &tx); err != nil {
		return nil, toStatus(ctx, err)
	}
	return &ledgerv1.CreateTransactionResponse{Transaction: transactionToProto(tx)}, nil
}

func (h *Handler) ListTransactions(ctx context.Context, req *ledgerv1.ListTransactionsRequest) (*ledgerv1.ListTransactionsResponse, error) {
	filter := domain.TransactionFilter{From: req.GetFrom(), To: req.GetTo(), Category: req.GetCategory()}
	txs, err := h.ledger.ListTransactions(ctx, req.GetUserId(), filter)
	if err != nil {
		return nil, toStatus(ctx, err)
	}

	res := &ledgerv1.ListTransactionsResponse{Transactions: make([]*ledgerv1.Transaction, 0, len(txs))}
	for _, tx := range txs {
		res.Transactions = append(res.Transactions, transactionToProto(tx))
	}
	return res, nil
}

func (h *Handler) SetBudget(ctx context.Context, req *ledgerv1.SetBudgetRequest) (*ledgerv1.SetBudgetResponse, error) {
	b := domain.Budget{
		UserID:   req.GetUserId(),
		Category: req.GetCategory(),
		Limit:    req.GetLimit(),
	}
	saved, err := h.ledger.SetBudget(ctx, b)
	if err != nil {
		return nil, toStatus(ctx, err)
	}
	return &ledgerv1.SetBudgetResponse{Budget: budgetToProto(saved)}, nil
}

func (h *Handler) ListBudgets(ctx context.Context, req *ledgerv1.ListBudgetsRequest) (*ledgerv1.ListBudgetsResponse, error) {
	budgets, err := h.ledger.ListBudgets(ctx, req.GetUserId())
	if err != nil {
		return nil, toStatus(ctx, err)
	}

	res := &ledgerv1.ListBudgetsResponse{Budgets: make([]*ledgerv1.Budget, 0, len(budgets))}
	for _, b := range budgets {
		res.Budgets = append(res.Budgets, budgetToProto(b))
	}
	return res, nil
}

func (h *Handler) GetReportSummary(ctx context.Context, req *ledgerv1.GetReportSummaryRequest) (*ledgerv1.GetReportSummaryResponse, error) {
	report, err := h.ledger.GetReportSummary(ctx, req.GetUserId(), req.GetFrom(), req.GetTo())
	if err != nil {
		return nil, toStatus(ctx, err)
	}

	res := &ledgerv1.GetReportSummaryResponse{
		From:       report.From,
		To:         report.To,
		Months:     int32(report.Months),
		Total:      report.Total,
		Categories: make([]*ledgerv1.CategorySummary, 0, len(report.Categories)),
	}
	for _, c := range report.Categories {
		res.Categories = append(res.Categories, &ledgerv1.CategorySummary{
			Category:  c.Category,
			Spent:     c.Spent,
			HasBudget: c.HasBudget(),
			Limit:     c.Limit,
			Percent:   c.Percent,
		})
	}
	return res, nil
}

func (h *Handler) ExportTransactions(ctx context.Context, req *ledgerv1.ExportTransactionsRequest) (*ledgerv1.ExportTransactionsResponse, error) {
	data, err := h.ledger.ExportTransactions(ctx, req.GetUserId(), req.GetFrom(), req.GetTo())
	if err != nil {
		return nil, toStatus(ctx, err)
	}
	return &ledgerv1.ExportTransactionsResponse{Csv: data}, nil
}

func (h *Handler) ImportTransactions(ctx context.Context, req *ledgerv1.ImportTransactionsRequest) (*ledgerv1.ImportTransactionsResponse, error) {
	res, err := h.ledger.ImportTransactions(ctx, req.GetUserId(), req.GetCsv())
	if err != nil {
		return nil, toStatus(ctx, err)
	}

	resp := &ledgerv1.ImportTransactionsResponse{
		Total:    int32(res.Total),
		Imported: int32(res.Imported),
		Failed:   int32(res.Failed()),
		Errors:   make([]*ledgerv1.ImportError, 0, len(res.Errors)),
	}
	for _, e := range res.Errors {
		resp.Errors = append(resp.Errors, &ledgerv1.ImportError{Line: int32(e.Line), Error: e.Message})
	}
	return resp, nil
}

func transactionToProto(tx domain.Transaction) *ledgerv1.Transaction {
	return &ledgerv1.Transaction{
		Id:          tx.ID,
		Amount:      tx.Amount,
		Category:    tx.Category,
		Description: tx.Description,
		Date:        tx.Date,
		CreatedAt:   timestamppb.New(tx.CreatedAt),
	}
}

func budgetToProto(b domain.Budget) *ledgerv1.Budget {
	return &ledgerv1.Budget{Category: b.Category, Limit: b.Limit}
}
