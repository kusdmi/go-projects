package main

import (
	"context"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"

	"golang.org/x/crypto/bcrypt"

	"example.com/finance/auth/internal/config"
	"example.com/finance/auth/internal/repository/postgres"
	"example.com/finance/auth/internal/token"
	authgrpc "example.com/finance/auth/internal/transport/grpc"
	"example.com/finance/auth/internal/usecase"
)

func main() {
	if err := run(); err != nil {
		slog.Error("auth stopped with error", "err", err)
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

	svc := usecase.New(
		postgres.NewUserRepository(db),
		token.NewIssuer(cfg.JWTSecret, cfg.JWTTTL),
		bcrypt.DefaultCost,
	)

	lis, err := net.Listen("tcp", cfg.GRPCAddr)
	if err != nil {
		return err
	}
	srv := authgrpc.NewServer(svc)

	errCh := make(chan error, 1)
	go func() {
		slog.Info("auth started", "addr", cfg.GRPCAddr, "jwt_ttl", cfg.JWTTTL.String())
		errCh <- srv.Serve(lis)
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		slog.Info("shutting down auth")
	}

	srv.GracefulStop()
	return nil
}
