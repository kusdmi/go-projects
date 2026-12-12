# Собирается из корня репозитория: gateway зависит от модуля api (replace ../api в go.mod).
# go.work в образ не копируем, каждый сервис собирается только со своими зависимостями.
FROM golang:1.27-alpine AS build
WORKDIR /src
ENV GOWORK=off

COPY api/go.mod api/go.sum api/
COPY gateway/go.mod gateway/go.sum gateway/
RUN cd gateway && go mod download

COPY api/ api/
COPY gateway/ gateway/
RUN cd gateway && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/gateway ./cmd

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/gateway /gateway
EXPOSE 8080
ENTRYPOINT ["/gateway"]
