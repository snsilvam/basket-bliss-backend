FROM golang:1.26-alpine AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -o api ./cmd/api

FROM gcr.io/distroless/base-debian12

WORKDIR /app
COPY --from=builder /app/api /app/api

# Cloud Run define PORT=8080; HOST vacío escucha en todas las interfaces.
EXPOSE 8080
CMD ["/app/api"]
