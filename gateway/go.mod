module example.com/finance/gateway

go 1.27.1

require (
	example.com/finance/api v0.0.0
	github.com/golang-jwt/jwt/v5 v5.4.0
	google.golang.org/grpc v1.86.0
	google.golang.org/protobuf v1.36.12
)

require (
	golang.org/x/net v0.60.0 // indirect
	golang.org/x/sys v0.48.0 // indirect
	golang.org/x/text v0.42.0 // indirect
	google.golang.org/genproto/googleapis/rpc v0.0.0-20260921155816-b14227669459 // indirect
)

replace example.com/finance/api => ../api
