# Собирается из корня репозитория: ledger зависит от модуля api (replace ../api в go.mod).
FROM golang:1.27-alpine AS build
WORKDIR /src
ENV GOWORK=off

COPY api/go.mod api/go.sum api/
COPY ledger/go.mod ledger/go.sum ledger/
RUN cd ledger && go mod download

COPY api/ api/
COPY ledger/ ledger/
RUN cd ledger && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/ledger ./cmd

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/ledger /ledger
EXPOSE 9090
ENTRYPOINT ["/ledger"]
