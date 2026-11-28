# Backend Go tools: migrator and seeder.
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY backend/ ./
RUN CGO_ENABLED=0 go build -trimpath -o /out/catalina-migrate ./cmd/migrate

FROM postgres:18-alpine
COPY --from=build /out/catalina-migrate /usr/local/bin/catalina-migrate
COPY config/dockerfiles/catalina-seed.sh /usr/local/bin/catalina-seed
RUN chmod 755 /usr/local/bin/catalina-migrate /usr/local/bin/catalina-seed
