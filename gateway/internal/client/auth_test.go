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

	authv1 "example.com/finance/api/gen/auth/v1"
)

type fakeAuthServer struct {
	authv1.UnimplementedAuthServiceServer
	lastEmail    string
	lastPassword string
}

func (s *fakeAuthServer) Register(_ context.Context, req *authv1.RegisterRequest) (*authv1.RegisterResponse, error) {
	s.lastEmail, s.lastPassword = req.GetEmail(), req.GetPassword()
	return &authv1.RegisterResponse{User: &authv1.User{
		Id:        5,
		Email:     req.GetEmail(),
		CreatedAt: timestamppb.New(time.Date(2025, 9, 10, 0, 0, 0, 0, time.UTC)),
	}}, nil
}

func (s *fakeAuthServer) Login(_ context.Context, req *authv1.LoginRequest) (*authv1.LoginResponse, error) {
	if req.GetPassword() != "secret123" {
		return nil, status.Error(codes.Unauthenticated, "invalid email or password")
	}
	return &authv1.LoginResponse{Token: "signed-token"}, nil
}

func newTestAuth(t *testing.T, srv authv1.AuthServiceServer) *Auth {
	t.Helper()

	lis := bufconn.Listen(1 << 20)
	s := grpc.NewServer()
	authv1.RegisterAuthServiceServer(s, srv)
	go func() { _ = s.Serve(lis) }()
	t.Cleanup(s.Stop)

	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithUnaryInterceptor(timeoutInterceptor(time.Second)),
	)
	if err != nil {
		t.Fatalf("dial bufconn: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	return &Auth{conn: conn, api: authv1.NewAuthServiceClient(conn)}
}

func TestAuthRegister(t *testing.T) {
	srv := &fakeAuthServer{}
	a := newTestAuth(t, srv)

	u, err := a.Register(context.Background(), "user@mail.ru", "secret123")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if srv.lastEmail != "user@mail.ru" || srv.lastPassword != "secret123" {
		t.Errorf("credentials were not passed: %q %q", srv.lastEmail, srv.lastPassword)
	}
	if u.ID != 5 || u.Email != "user@mail.ru" || u.CreatedAt.IsZero() {
		t.Errorf("unexpected user: %+v", u)
	}
}

func TestAuthLogin(t *testing.T) {
	a := newTestAuth(t, &fakeAuthServer{})

	token, err := a.Login(context.Background(), "user@mail.ru", "secret123")
	if err != nil || token != "signed-token" {
		t.Errorf("expected token, got %q, err %v", token, err)
	}

	_, err = a.Login(context.Background(), "user@mail.ru", "wrong")
	if code := status.Code(err); code != codes.Unauthenticated {
		t.Errorf("expected Unauthenticated status, got %v", err)
	}
}
