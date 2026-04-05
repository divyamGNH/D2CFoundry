# Build stage
FROM golang:1.25-alpine AS builder
WORKDIR /app

# Copy dependency files first for better layer caching
COPY go.mod go.sum ./
RUN go mod download

# Copy source and build
COPY . .
RUN CGO_ENABLED=0 go build -o server .

# Run stage
FROM alpine:3.19
WORKDIR /app

# Copy binary from builder
COPY --from=builder /app/server .
COPY ssl ./ssl

# HTTP (signalling), STUN (UDP), TURN (UDP), TURN relay port range (UDP)
EXPOSE 8090/tcp 3478/udp 3479/udp 60000-60100/udp

ENTRYPOINT ["./server"]
