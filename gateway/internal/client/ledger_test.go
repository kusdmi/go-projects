package client

import (
	"context"
	"net"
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

func (s *fakeServer) ListBudgets(_ context.Context, req *ledgerv1.ListBudgetsRequest) (*ledgerv1.ListBudgetsResponse, error) {
	s.lastUserID = req.GetUserId()
	return &ledgerv1.ListBudgetsResponse{Budgets: []*ledgerv1.Budget{{Category: "food", Limit: 500000}}}, nil
}

// newTestLedger поднимает fakeServer в памяти через bufconn и возвращает клиент к нему.
func newTestLedger(t *testing.T, srv ledgerv1.LedgerServiceServer) *Ledger {
	t.Helper()

	lis := bufconn.Listen(1 << 20)
	s := grpc.NewServer()
	ledgerv1.RegisterLedgerServiceServer(s, srv)
	go func() { _ = s.Serve(lis) }()
	t.Cleanup(s.Stop)

	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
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
