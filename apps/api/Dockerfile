# Refresh base tags and manifest digests together across variants and Compose.
FROM golang:1.26.11-alpine3.24@sha256:ecb67f987aa1a57794c91d19ade7ae0209f2f0f5496aaef9e6ae85ddf92d02ab AS builder

WORKDIR /app

RUN apk add --no-cache gcc musl-dev

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=1 GOOS=linux go build -o main cmd/api-server/main.go

FROM ubuntu:22.04@sha256:b000e69a50ff940390233025e7a337fb8469b509e2334fa4d018ac30f3e18cdb AS mysql-binlog

RUN apt-get update && apt-get install -y --no-install-recommends mysql-server-core-8.0 && \
    mkdir /binlog && cp /usr/bin/mysqlbinlog /binlog/ && \
    ldd /usr/bin/mysqlbinlog | awk '/=> \// { print $3 } /^[[:space:]]*\/.*ld-linux/ { print $1 }' | xargs -r -I '{}' cp -L '{}' /binlog/ && \
    mv /binlog/ld-linux-*.so.* /binlog/loader

FROM mongo:8.0.38@sha256:9441accde1ef1963cd2c03f8b375d0e68fd0eec1ee087fb5735a4a688023e4f4 AS mongo-tools

RUN mkdir /mongo-tools && \
    for tool in mongodump mongorestore; do \
        bin="$(command -v "$tool")" && cp "$bin" /mongo-tools/ && \
        ldd "$bin" | awk '/=> \// { print $3 } /^[[:space:]]*\/.*ld-linux/ { print $1 }' | xargs -r -I '{}' cp -L '{}' /mongo-tools/ || exit 1; \
    done && mv /mongo-tools/ld-linux-*.so.* /mongo-tools/loader

FROM alpine:3.25.0@sha256:69447917796609cfd4bc55d0e4989e311549510ca3c5ee4eb768e25dce5f78bc

RUN apk add --no-cache \
    sqlite-libs \
    postgresql18-client \
    mariadb-client \
    mariadb-connector-c && \
    pg_dump --version && mariadb-dump --version

COPY --from=mongo-tools /mongo-tools /opt/mongo-tools
RUN for tool in mongodump mongorestore; do \
        printf '#!/bin/sh\nexec /opt/mongo-tools/loader --library-path /opt/mongo-tools /opt/mongo-tools/%s "$@"\n' "$tool" > "/usr/local/bin/$tool" && \
        chmod +x "/usr/local/bin/$tool" && "$tool" --version || exit 1; \
    done

COPY --from=mysql-binlog /binlog /opt/mysql-binlog
RUN printf '%s\n' '#!/bin/sh' 'exec /opt/mysql-binlog/loader --library-path /opt/mysql-binlog /opt/mysql-binlog/mysqlbinlog "$@"' > /usr/local/bin/mysqlbinlog && \
    chmod +x /usr/local/bin/mysqlbinlog && mysqlbinlog --version

WORKDIR /app

COPY --from=builder /app/main .
COPY --from=builder /app/internal/database ./internal/database

RUN addgroup -g 10001 velld && adduser -D -H -u 10001 -G velld velld && \
    mkdir -p /app/data /app/backups && mkdir -m 700 /app/data/tmp && \
    chown -R 10001:10001 /app/data /app/backups && chmod 755 /tmp /var/tmp

ENV TMPDIR=/app/data/tmp
USER 10001:10001

EXPOSE 8080

CMD ["./main"]
