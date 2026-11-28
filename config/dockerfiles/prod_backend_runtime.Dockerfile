# Backend runtime: no Go, no air and no source code. The binary is mounted as a
# volume from /srv/catalina-support (see prod.yml).
FROM postgres:18-alpine

# The runner uses the official tools to create and verify the previous backup.
RUN apk add --no-cache ca-certificates tzdata

WORKDIR /app
