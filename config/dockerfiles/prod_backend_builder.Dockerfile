# Builds the Go backend. The binaries are published to /build for the production runtime.
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY backend/ ./
RUN CGO_ENABLED=0 go build -trimpath -o /build/catalina-support . && \
    CGO_ENABLED=0 go build -trimpath -o /build/catalina-migrate ./cmd/migrate
COPY config/dockerfiles/catalina-seed.sh /build/catalina-seed
RUN chmod 755 /build/catalina-seed
