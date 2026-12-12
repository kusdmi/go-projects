# Собирается из корня репозитория: auth зависит от модуля api (replace ../api в go.mod).
FROM golang:1.27-alpine AS build
WORKDIR /src
ENV GOWORK=off

COPY api/go.mod api/go.sum api/
COPY auth/go.mod auth/go.sum auth/
RUN cd auth && go mod download

COPY api/ api/
COPY auth/ auth/
RUN cd auth && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/auth ./cmd

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/auth /auth
EXPOSE 9091
ENTRYPOINT ["/auth"]
