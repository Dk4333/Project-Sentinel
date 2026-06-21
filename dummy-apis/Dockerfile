FROM golang:1.23-alpine AS builder

WORKDIR /app

COPY go.mod ./
# No go.sum needed — no external dependencies

ARG API_TYPE=primary
COPY ${API_TYPE}.go ./main.go

RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /api-server ./main.go

FROM alpine:3.19

RUN apk --no-cache add ca-certificates
COPY --from=builder /api-server /api-server

ENTRYPOINT ["/api-server"]
