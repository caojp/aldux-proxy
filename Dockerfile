FROM golang:1.21-alpine AS builder

RUN apk add --no-cache git make gcc musl-dev

WORKDIR /build

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o aldux-proxy-server ./internal/server

FROM alpine:3.18

RUN apk add --no-cache ca-certificates tzdata

RUN addgroup -g 1000 aldux && \
    adduser -u 1000 -G aldux -s /bin/sh -D aldux

WORKDIR /app

COPY --from=builder /build/aldux-proxy-server .
COPY --from=builder /build/configs ./configs

RUN chown -R aldux:aldux /app

USER aldux

EXPOSE 443 9090

VOLUME ["/app/data", "/app/certs"]

HEALTHCHECK --interval=30s --timeout=10s --start-period=5s --retries=3 \
    CMD wget --no-verbose --tries=1 --spider http://127.0.0.1:9090/health || exit 1

ENTRYPOINT ["./aldux-proxy-server"]
CMD ["-config", "/app/configs/server.yaml"]
