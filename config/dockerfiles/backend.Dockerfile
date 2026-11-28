# Go backend for development: the code and migrations are mounted as volumes.
FROM golang:1.27-alpine

RUN apk add --no-cache postgresql-client ca-certificates tzdata

WORKDIR /app
EXPOSE 11002
CMD ["go", "run", "."]
