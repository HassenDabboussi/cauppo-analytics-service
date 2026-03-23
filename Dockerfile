FROM golang:1.26-alpine AS builder
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY cmd ./cmd
COPY contracts ./contracts
COPY internal ./internal

RUN CGO_ENABLED=0 GOOS=linux go build -o /out/server ./cmd/server

FROM alpine:3.21
WORKDIR /app

RUN apk add --no-cache ca-certificates wget && addgroup -g 1001 -S app && adduser -S -D -H -u 1001 -G app app

ENV PORT=8083

COPY --from=builder --chown=1001:1001 /out/server ./server

USER 1001:1001

EXPOSE 8083

HEALTHCHECK --interval=30s --timeout=5s --start-period=15s --retries=3 CMD wget -qO- http://127.0.0.1:${PORT}/health || exit 1

CMD ["./server"]