package ledger

import (
	"os"
	"strings"
	"testing"

	"example.com/finance/ledger/internal/db"
)

func TestMain(m *testing.M) {
	if dsn := os.Getenv("TEST_POSTGRES_DSN"); dsn != "" {
		os.Setenv("DATABASE_URL", dsn)
		if err := db.Connect(); err != nil {
			panic("connect to test database: " + err.Error())
		}
	}
	os.Exit(m.Run())
}

func TestAddTransactionWithBudget(t *testing.T) {
	if db.DB == nil {
		t.Skip("TEST_POSTGRES_DSN is not set")
	}
	_ = Reset()

	if err := SetBudget(Budget{Category: "food", Limit: 5000}); err != nil {
		t.Fatalf("failed to set budget: %v", err)
	}

	tx1 := Transaction{Amount: 1500, Category: "food", Date: "2025-09-10"}
	if err := AddTransaction(&tx1); err != nil { // Передаем указатель
		t.Errorf("expected success, got error: %v", err)
	}

	txs, _ := ListTransactions() // Возвращает 2 значения
	if len(txs) != 1 {
		t.Errorf("expected 1 transaction, got %d", len(txs))
	}

	tx2 := Transaction{Amount: 4000, Category: "food", Date: "2025-09-11"}
	err := AddTransaction(&tx2) // Передаем указатель
	if err == nil {
		t.Fatal("expected budget exceeded error, got nil")
	}
	if !strings.Contains(err.Error(), "budget exceeded") {
		t.Errorf("expected 'budget exceeded' error, got: %v", err)
	}

	txs, _ = ListTransactions()
	if len(txs) != 1 {
		t.Errorf("expected 1 transaction after rejection, got %d", len(txs))
	}
}
