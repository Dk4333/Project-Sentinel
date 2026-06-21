FROM golang:1.23-alpine AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

# Build both binaries with optimizations
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /sentinel ./cmd/sentinel/
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /loadgen ./cmd/loadgen/

FROM alpine:3.19

RUN apk --no-cache add ca-certificates

COPY --from=builder /sentinel /sentinel
COPY --from=builder /loadgen /loadgen

EXPOSE 8080

ENTRYPOINT ["/sentinel"]
