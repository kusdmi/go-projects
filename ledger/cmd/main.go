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

	rdb, err := cache.Connect(ctx, cfg.RedisAddr, cfg.RedisPassword, cfg.RedisDB)
	if err != nil {
		return err
	}
	defer rdb.Close()

	svc := usecase.New(
		postgres.NewBudgetRepository(db),
		postgres.NewTransactionRepository(db),
		cache.New(rdb),
		cfg.ReportCacheTTL,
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
