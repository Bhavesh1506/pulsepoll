# Stage 1: Build static Go binary
FROM golang:1.22-alpine AS builder

RUN apk add --no-cache git ca-certificates tzdata

WORKDIR /app

COPY go.mod go.sum* ./
RUN go mod download

COPY . .
RUN go mod tidy && CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /app/server ./cmd/server

# Stage 2: Minimal runtime image
FROM alpine:3.20

RUN apk add --no-cache ca-certificates tzdata && \
    adduser -D -H -s /sbin/nologin appuser

WORKDIR /app
COPY --from=builder /app/server /app/server

USER appuser

EXPOSE 8080

ENV GIN_MODE=release
ENV PORT=8080

CMD ["/app/server"]
