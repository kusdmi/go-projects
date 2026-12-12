// Package grpc — gRPC-транспорт Auth: переводит запросы из proto в вызовы usecase и обратно.
package grpc

import (
	"context"

	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/timestamppb"

	authv1 "example.com/finance/api/gen/auth/v1"
	"example.com/finance/auth/internal/domain"
)

// Auth — операции usecase, которые нужны gRPC-хендлерам.
type Auth interface {
	Register(ctx context.Context, email, password string) (domain.User, error)
	Login(ctx context.Context, email, password string) (string, error)
}

// NewServer создаёт gRPC-сервер с зарегистрированным AuthService.
func NewServer(a Auth) *grpc.Server {
	srv := grpc.NewServer(grpc.ChainUnaryInterceptor(recoverInterceptor, loggingInterceptor))
	authv1.RegisterAuthServiceServer(srv, NewHandler(a))
	return srv
}

type Handler struct {
	authv1.UnimplementedAuthServiceServer
	auth Auth
}

func NewHandler(a Auth) *Handler {
	return &Handler{auth: a}
}

func (h *Handler) Register(ctx context.Context, req *authv1.RegisterRequest) (*authv1.RegisterResponse, error) {
	u, err := h.auth.Register(ctx, req.GetEmail(), req.GetPassword())
	if err != nil {
		return nil, toStatus(ctx, err)
	}
	return &authv1.RegisterResponse{User: &authv1.User{
		Id:        u.ID,
		Email:     u.Email,
		CreatedAt: timestamppb.New(u.CreatedAt),
	}}, nil
}

func (h *Handler) Login(ctx context.Context, req *authv1.LoginRequest) (*authv1.LoginResponse, error) {
	token, err := h.auth.Login(ctx, req.GetEmail(), req.GetPassword())
	if err != nil {
		return nil, toStatus(ctx, err)
	}
	return &authv1.LoginResponse{Token: token}, nil
}
