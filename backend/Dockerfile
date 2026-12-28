# Multi-stage production Dockerfile for VOXPOP Go API
FROM golang:alpine AS builder

ENV GOTOOLCHAIN=auto \
    CGO_ENABLED=0 \
    GOOS=linux

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY cmd/ ./cmd/
COPY internal/ ./internal/

RUN go build -trimpath -ldflags="-s -w" -o /app/voxpop-api ./cmd/api

FROM alpine:3.21

RUN apk add --no-cache ca-certificates tzdata \
    && addgroup -S voxpop \
    && adduser -S voxpop -G voxpop

WORKDIR /app

COPY --from=builder /app/voxpop-api /app/voxpop-api
RUN chown -R voxpop:voxpop /app

USER voxpop

EXPOSE 8080

CMD ["./voxpop-api"]
