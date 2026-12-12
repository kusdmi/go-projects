# Собирается из корня репозитория: gateway зависит от модуля ledger через go.work.
FROM golang:1.27-alpine AS build
WORKDIR /src

COPY go.work go.work.sum ./
COPY gateway/go.mod gateway/
COPY ledger/go.mod ledger/go.sum ledger/
RUN go mod download

COPY gateway/ gateway/
COPY ledger/ ledger/
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/gateway ./gateway/cmd

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/gateway /gateway
EXPOSE 8080
ENTRYPOINT ["/gateway"]
