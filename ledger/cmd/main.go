package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"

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
		slog.Warn("redis unavailable at start, cache will be used when it is back", "addr", cfg.RedisAddr, "err", err)
	}
	defer rdb.Close()
	metrics := cache.NewMetrics(prometheus.DefaultRegisterer)
	caches := usecase.Caches{
		Reports:    cache.New(rdb, "reports", metrics),
		ReportTTL:  cfg.ReportCacheTTL,
		Budgets:    cache.New(rdb, "budgets", metrics),
		BudgetsTTL: cfg.BudgetsCacheTTL,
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

	mux := http.NewServeMux()
	mux.Handle("GET /metrics", promhttp.Handler())
	metricsSrv := &http.Server{Addr: cfg.MetricsAddr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}

	errCh := make(chan error, 2)
	go func() {
		slog.Info("ledger started", "addr", cfg.GRPCAddr)
		errCh <- srv.Serve(lis)
	}()
	go func() {
		slog.Info("metrics server started", "addr", cfg.MetricsAddr)
		if err := metricsSrv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		srv.Stop()
		metricsSrv.Close()
		return err
	case <-ctx.Done():
		slog.Info("shutting down ledger")
	}

	srv.GracefulStop()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := metricsSrv.Shutdown(shutdownCtx); err != nil {
		return err
	}
	return nil
}
