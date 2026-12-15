package main

import (
	"context"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"

	"example.com/finance/ledger/internal/cache"
	"example.com/finance/ledger/internal/config"
	"example.com/finance/ledger/internal/repository/postgres"
	ledgergrpc "example.com/finance/ledger/internal/transport/grpc"
	"example.com/finance/ledger/internal/usecase"
)

func main() {
	if err := run(); err != nil {
		slog.Error("ledger stopped with error", "err", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel})))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := postgres.Open(ctx, cfg.PostgresDSN)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := postgres.Migrate(db); err != nil {
		return err
	}

	caches := usecase.Caches{ReportTTL: cfg.ReportCacheTTL, BudgetsTTL: cfg.BudgetsCacheTTL}
	rdb, err := cache.Connect(ctx, cfg.RedisAddr, cfg.RedisPassword, cfg.RedisDB)
	if err != nil {
		slog.Warn("redis unavailable, working without cache", "addr", cfg.RedisAddr, "err", err)
	} else {
		defer rdb.Close()
		c := cache.New(rdb)
		caches.Reports, caches.Budgets = c, c
	}

	svc := usecase.New(
		postgres.NewBudgetRepository(db),
		postgres.NewTransactionRepository(db),
		postgres.NewSnapshotRepository(db),
		caches,
	)

	lis, err := net.Listen("tcp", cfg.GRPCAddr)
	if err != nil {
		return err
	}
	srv := ledgergrpc.NewServer(svc)

	errCh := make(chan error, 1)
	go func() {
		slog.Info("ledger started", "addr", cfg.GRPCAddr)
		errCh <- srv.Serve(lis)
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		slog.Info("shutting down ledger")
	}

	srv.GracefulStop()
	return nil
}
