FROM golang:1.22-alpine AS builder
WORKDIR /app

COPY go.mod go.sum* ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o gateway .

FROM alpine:3.20
RUN apk --no-cache add ca-certificates tzdata
WORKDIR /app

COPY --from=builder /app/gateway /app/gateway
COPY config.yaml /app/config.yaml

ENV GATEWAY_CONFIG=/app/config.yaml
EXPOSE 8080

ENTRYPOINT ["/app/gateway"]
