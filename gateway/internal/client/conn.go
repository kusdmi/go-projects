package client

import (
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/backoff"
	"google.golang.org/grpc/credentials/insecure"
)

// reconnectMaxDelay ограничивает паузу между попытками переподключения. По умолчанию в gRPC
// она растёт до 2 минут, и после перезапуска сервиса Gateway долго отвечал бы 503.
const reconnectMaxDelay = 2 * time.Second

// newConn создаёт соединение с ленивым подключением: Gateway стартует, даже если сервис ещё не поднялся.
func newConn(addr string, timeout time.Duration) (*grpc.ClientConn, error) {
	bc := backoff.DefaultConfig
	bc.MaxDelay = reconnectMaxDelay
	return grpc.NewClient(addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithConnectParams(grpc.ConnectParams{Backoff: bc}),
		grpc.WithUnaryInterceptor(timeoutInterceptor(timeout)),
	)
}
