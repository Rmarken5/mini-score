# syntax=docker/dockerfile:1

FROM golang:1.27.5-alpine AS build

WORKDIR /app

# Copy go.mod and go.sum files separately to leverage Docker layer caching
COPY go.mod go.sum ./

# Download Go module dependencies
RUN go mod download

# Copy the rest of the source code
COPY . .

# Build a static binary
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o mini-score ./service/cmd/server/main.go

FROM alpine:latest

RUN apk add --no-cache ca-certificates tzdata \
    && addgroup -S app \
    && adduser -S -G app -H -s /sbin/nologin app

WORKDIR /app

COPY --from=build --chown=app:app /app/mini-score ./mini-score

USER app

EXPOSE 8080

CMD ["./mini-score"]
