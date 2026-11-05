# ─── Stage 1: Build ───────────────────────────────────────────────────────────
FROM golang:1.25-alpine AS builder

# Install git for go module fetching
RUN apk add --no-cache git

WORKDIR /app

# Cache dependencies separately from source for faster rebuilds
COPY go.mod go.sum ./
RUN go mod download

# Copy all source
COPY . .

# Build the API binary (statically linked for distroless final image)
RUN CGO_ENABLED=0 GOOS=linux go build -a -installsuffix cgo -o api ./cmd/api

# ─── Stage 2: Final Image ─────────────────────────────────────────────────────
FROM alpine:3.19

# ca-certificates needed for HTTPS calls to Vault / NIDP eSignet
RUN apk add --no-cache ca-certificates tzdata

WORKDIR /app

# Copy binary from builder stage
COPY --from=builder /app/api .

# Copy web templates (served at runtime)
COPY --from=builder /app/web ./web

# The API listens on 8080; simulator (when FAYDA_MODE=simulator) uses 8081
EXPOSE 8080 8081

CMD ["./api"]
