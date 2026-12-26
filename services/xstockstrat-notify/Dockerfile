FROM golang:1.27-alpine AS builder
WORKDIR /app
COPY packages/proto/ ../../packages/proto/
COPY services/xstockstrat-notify/go.mod services/xstockstrat-notify/go.sum ./
RUN go mod download
COPY services/xstockstrat-notify/ .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o service ./cmd/server

# hadolint ignore=DL3007
FROM gcr.io/distroless/static-debian12:latest
WORKDIR /app
COPY --from=builder /app/service .
EXPOSE 50059
ENTRYPOINT ["/app/service"]
