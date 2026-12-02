# Multi-stage build for RailCompanion Go server
FROM golang:1.24-alpine AS builder

WORKDIR /app
ENV GOTOOLCHAIN=auto
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o railcompanion cmd/server/main.go

FROM alpine:3.20
WORKDIR /app

COPY --from=builder /app/railcompanion .
COPY --from=builder /app/web ./web
COPY --from=builder /app/migrations ./migrations

EXPOSE 8080
CMD ["./railcompanion"]
