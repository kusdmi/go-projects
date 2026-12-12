package client

import (
	"context"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/connectivity"
	"google.golang.org/grpc/status"
)

// timeoutInterceptor ограничивает время одного вызова. Если время вышло, а соединение
// так и не установилось (сервис остановлен, имя не резолвится), возвращает Unavailable:
// это недоступность сервиса, а не медленный ответ.
func timeoutInterceptor(timeout time.Duration) grpc.UnaryClientInterceptor {
	return func(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {
		ctx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()

		err := invoker(ctx, method, req, reply, cc, opts...)
		if status.Code(err) == codes.DeadlineExceeded && cc.GetState() != connectivity.Ready {
			return status.Errorf(codes.Unavailable, "no connection within %s: %s", timeout, status.Convert(err).Message())
		}
		return err
	}
}
