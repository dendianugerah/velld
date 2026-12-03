FROM golang:1.24-alpine AS builder

WORKDIR /app

RUN apk add --no-cache gcc musl-dev

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=1 GOOS=linux go build -o main cmd/api-server/main.go

FROM postgres:19-alpine AS pg19

FROM alpine:latest

RUN apk add --no-cache \
    sqlite-libs \
    mysql-client \
    mongodb-tools \
    redis \
    mariadb-connector-c \
    zstd-libs \
    lz4-libs \
    libldap

COPY --from=pg19 /usr/local/bin/pg_dump /usr/local/bin/pg_dump
COPY --from=pg19 /usr/local/bin/pg_restore /usr/local/bin/pg_restore
COPY --from=pg19 /usr/local/bin/psql /usr/local/bin/psql
COPY --from=pg19 /usr/local/lib/ /usr/local/lib/

WORKDIR /app

COPY --from=builder /app/main .
COPY --from=builder /app/internal/database ./internal/database

EXPOSE 8080

CMD ["./main"]
