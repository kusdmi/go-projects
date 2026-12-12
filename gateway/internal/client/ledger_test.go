package client

import (
	"context"
	"net"
	"reflect"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/types/known/timestamppb"

	ledgerv1 "example.com/finance/api/gen/ledger/v1"
)

type fakeServer struct {
	ledgerv1.UnimplementedLedgerServiceServer
	lastUserID int64
	lastList   *ledgerv1.ListTransactionsRequest
	lastCSV    []byte
	delay      time.Duration
}

func (s *fakeServer) ListTransactions(_ context.Context, req *ledgerv1.ListTransactionsRequest) (*ledgerv1.ListTransactionsResponse, error) {
	s.lastList = req
	return &ledgerv1.ListTransactionsResponse{Transactions: []*ledgerv1.Transaction{{Id: 1, Amount: 100, Category: "food"}}}, nil
}

func (s *fakeServer) CreateTransaction(_ context.Context, req *ledgerv1.CreateTransactionRequest) (*ledgerv1.CreateTransactionResponse, error) {
	s.lastUserID = req.GetUserId()
	if req.GetCategory() == "fail" {
		return nil, status.Error(codes.FailedPrecondition, "budget exceeded")
	}
	return &ledgerv1.CreateTransactionResponse{Transaction: &ledgerv1.Transaction{
		Id:        1,
		Amount:    req.GetAmount(),
		Category:  req.GetCategory(),
		Date:      req.GetDate(),
		CreatedAt: timestamppb.New(time.Date(2025, 9, 10, 0, 0, 0, 0, time.UTC)),
	}}, nil
}

func (s *fakeServer) ListBudgets(ctx context.Context, req *ledgerv1.ListBudgetsRequest) (*ledgerv1.ListBudgetsResponse, error) {
	s.lastUserID = req.GetUserId()
	if s.delay > 0 {
		select {
		case <-time.After(s.delay):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return &ledgerv1.ListBudgetsResponse{Budgets: []*ledgerv1.Budget{{Category: "food", Limit: 500000}}}, nil
}

func (s *fakeServer) GetReportSummary(_ context.Context, req *ledgerv1.GetReportSummaryRequest) (*ledgerv1.GetReportSummaryResponse, error) {
	s.lastUserID = req.GetUserId()
	return &ledgerv1.GetReportSummaryResponse{From: req.GetFrom(), To: req.GetTo(), Months: 1, Total: 75050, Categories: []*ledgerv1.CategorySummary{
		{Category: "food", Spent: 45050, HasBudget: true, Limit: 100000, Percent: 45.05},
		{Category: "taxi", Spent: 30000},
	}}, nil
}

func (s *fakeServer) ExportTransactions(_ context.Context, req *ledgerv1.ExportTransactionsRequest) (*ledgerv1.ExportTransactionsResponse, error) {
	s.lastUserID = req.GetUserId()
	return &ledgerv1.ExportTransactionsResponse{Csv: []byte("date,amount,category,description\n")}, nil
}

// newTestLedger поднимает fakeServer в памяти через bufconn и возвращает клиент к нему.
func (s *fakeServer) ImportTransactions(_ context.Context, req *ledgerv1.ImportTransactionsRequest) (*ledgerv1.ImportTransactionsResponse, error) {
	s.lastUserID = req.GetUserId()
	s.lastCSV = req.GetCsv()
	return &ledgerv1.ImportTransactionsResponse{Total: 2, Imported: 1, Failed: 1, Errors: []*ledgerv1.ImportError{
		{Line: 3, Error: "invalid date"},
	}}, nil
}

func newTestLedger(t *testing.T, srv ledgerv1.LedgerServiceServer) *Ledger {
	t.Helper()

	lis := bufconn.Listen(1 << 20)
	s := grpc.NewServer()
	ledgerv1.RegisterLedgerServiceServer(s, srv)
	go func() { _ = s.Serve(lis) }()
	t.Cleanup(s.Stop)

	return newTestClient(t, func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }, time.Second)
}

func newTestClient(t *testing.T, dial func(context.Context, string) (net.Conn, error), timeout time.Duration) *Ledger {
	t.Helper()

	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(dial),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithUnaryInterceptor(timeoutInterceptor(timeout)),
	)
	if err != nil {
		t.Fatalf("dial bufconn: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	return &Ledger{conn: conn, api: ledgerv1.NewLedgerServiceClient(conn)}
}

func TestCreateTransaction(t *testing.T) {
	srv := &fakeServer{}
	l := newTestLedger(t, srv)

	tx, err := l.CreateTransaction(context.Background(), 42, Transaction{Amount: 45000, Category: "food", Date: "2025-09-10"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if srv.lastUserID != 42 {
		t.Errorf("expected user_id 42 in request, got %d", srv.lastUserID)
	}
	if tx.ID != 1 || tx.Amount != 45000 || tx.Category != "food" || tx.Date != "2025-09-10" || tx.CreatedAt.IsZero() {
		t.Errorf("unexpected transaction: %+v", tx)
	}
}

func TestCreateTransactionKeepsStatus(t *testing.T) {
	l := newTestLedger(t, &fakeServer{})

	_, err := l.CreateTransaction(context.Background(), 1, Transaction{Category: "fail"})
	st, ok := status.FromError(err)
	if !ok || st.Code() != codes.FailedPrecondition || st.Message() != "budget exceeded" {
		t.Errorf("expected FailedPrecondition status, got %v", err)
	}
}

func TestListBudgets(t *testing.T) {
	srv := &fakeServer{}
	l := newTestLedger(t, srv)

	budgets, err := l.ListBudgets(context.Background(), 7)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if srv.lastUserID != 7 {
		t.Errorf("expected user_id 7 in request, got %d", srv.lastUserID)
	}
	if len(budgets) != 1 || budgets[0] != (Budget{Category: "food", Limit: 500000}) {
		t.Errorf("unexpected budgets: %+v", budgets)
	}
}

func TestSlowLedgerIsTimeout(t *testing.T) {
	lis := bufconn.Listen(1 << 20)
	s := grpc.NewServer()
	ledgerv1.RegisterLedgerServiceServer(s, &fakeServer{delay: time.Second})
	go func() { _ = s.Serve(lis) }()
	t.Cleanup(s.Stop)

	l := newTestClient(t, func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }, 100*time.Millisecond)

	_, err := l.ListBudgets(context.Background(), 1)
	if code := status.Code(err); code != codes.DeadlineExceeded {
		t.Errorf("expected DeadlineExceeded from connected but slow ledger, got %v", err)
	}
}

func TestUnreachableLedgerIsUnavailable(t *testing.T) {
	// Дозвон висит до отмены, как при долгом резолве имени остановленного сервиса.
	hang := func(ctx context.Context, _ string) (net.Conn, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	l := newTestClient(t, hang, 100*time.Millisecond)

	start := time.Now()
	_, err := l.ListBudgets(context.Background(), 1)
	if code := status.Code(err); code != codes.Unavailable {
		t.Errorf("expected Unavailable when connection is not established, got %v", err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Errorf("call must be limited by timeout, took %v", elapsed)
	}
}

func TestGetReportSummary(t *testing.T) {
	srv := &fakeServer{}
	l := newTestLedger(t, srv)

	report, err := l.GetReportSummary(context.Background(), 3, "2025-09-01", "2025-09-30")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := Report{From: "2025-09-01", To: "2025-09-30", Months: 1, Total: 75050, Categories: []CategorySummary{
		{Category: "food", Spent: 45050, HasBudget: true, Limit: 100000, Percent: 45.05},
		{Category: "taxi", Spent: 30000},
	}}
	if srv.lastUserID != 3 || !reflect.DeepEqual(report, want) {
		t.Errorf("unexpected report for user %d: %+v", srv.lastUserID, report)
	}
}

func TestExportTransactions(t *testing.T) {
	srv := &fakeServer{}
	l := newTestLedger(t, srv)

	data, err := l.ExportTransactions(context.Background(), 5, "2025-09-01", "2025-09-30")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if srv.lastUserID != 5 || string(data) != "date,amount,category,description\n" {
		t.Errorf("unexpected export for user %d: %q", srv.lastUserID, data)
	}
}

func TestListTransactions(t *testing.T) {
	srv := &fakeServer{}
	l := newTestLedger(t, srv)

	txs, err := l.ListTransactions(context.Background(), 2, TransactionFilter{From: "2025-09-01", To: "2025-09-30", Category: "food"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	req := srv.lastList
	if req.GetUserId() != 2 || req.GetFrom() != "2025-09-01" || req.GetTo() != "2025-09-30" || req.GetCategory() != "food" {
		t.Errorf("filter was not passed to ledger: %v", req)
	}
	if len(txs) != 1 || txs[0].ID != 1 {
		t.Errorf("unexpected transactions: %+v", txs)
	}
}

func TestImportTransactions(t *testing.T) {
	srv := &fakeServer{}
	l := newTestLedger(t, srv)

	data := []byte("date,amount,category,description\n")
	res, err := l.ImportTransactions(context.Background(), 7, data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if srv.lastUserID != 7 || string(srv.lastCSV) != string(data) {
		t.Errorf("expected csv of user 7 to be sent, got user %d, csv %q", srv.lastUserID, srv.lastCSV)
	}
	want := ImportResult{Total: 2, Imported: 1, Failed: 1, Errors: []ImportError{{Line: 3, Message: "invalid date"}}}
	if !reflect.DeepEqual(res, want) {
		t.Errorf("got %+v, want %+v", res, want)
	}
}
