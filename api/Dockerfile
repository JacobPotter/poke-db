FROM golang:1.23-bookworm AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

# Build into /out: /app/dispatcher and /app/worker are source package directories.
RUN go build -buildvcs=false -o /out/poke-api ./main.go \
    && go build -buildvcs=false -o /out/dispatcher ./cmd/dispatcher \
    && go build -buildvcs=false -o /out/worker ./cmd/worker

FROM debian:bookworm-slim

WORKDIR /app

RUN apt-get update && apt-get install -y ca-certificates && rm -rf /var/lib/apt/lists/*

COPY --from=builder /out/poke-api /out/dispatcher /out/worker /app/

EXPOSE 8080

CMD ["/app/poke-api"]
