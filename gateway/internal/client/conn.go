package client

import (
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/backoff"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/resolver/dns"
)

// reconnectMaxDelay ограничивает паузу между попытками переподключения. По умолчанию в gRPC
// она растёт до 2 минут, и после перезапуска сервиса Gateway долго отвечал бы 503.
const reconnectMaxDelay = 2 * time.Second

// dnsMinInterval — как часто клиент может заново спрашивать DNS. В gRPC по умолчанию 30 секунд
// после каждого успешного ответа: при перезапуске контейнера DNS ещё успевает вернуть старый IP,
// и новый Gateway узнал бы только через 30 секунд, всё это время отвечая 503.
const dnsMinInterval = time.Second

// ConfigureDNS настраивает DNS-резолвер gRPC. Вызывается один раз при старте, до создания клиентов.
func ConfigureDNS() {
	dns.SetMinResolutionInterval(dnsMinInterval)
}

// newConn создаёт соединение с ленивым подключением: Gateway стартует, даже если сервис ещё не поднялся.
// Адрес — в формате gRPC, например dns:///ledger:9090; без схемы тоже используется DNS.
func newConn(addr string, timeout time.Duration) (*grpc.ClientConn, error) {
	bc := backoff.DefaultConfig
	bc.MaxDelay = reconnectMaxDelay
	return grpc.NewClient(addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithConnectParams(grpc.ConnectParams{Backoff: bc}),
		grpc.WithUnaryInterceptor(timeoutInterceptor(timeout)),
	)
}
