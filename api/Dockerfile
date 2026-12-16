FROM golang:1.26-bookworm AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

# Reported as the service.version trace attribute; CI passes the image tag.
ARG VERSION=dev
ENV LDFLAGS="-X github.com/JacobPotter/poke-db/api/telemetry.Version=${VERSION}"

# Build into /out: /app/dispatcher and /app/worker are source package directories.
# queue-admin ships too, so the DLQ can be drained with kubectl exec. newsletter is
# run weekly by a CronJob.
RUN go build -buildvcs=false -ldflags="$LDFLAGS" -o /out/poke-api ./main.go \
    && go build -buildvcs=false -ldflags="$LDFLAGS" -o /out/dispatcher ./cmd/dispatcher \
    && go build -buildvcs=false -ldflags="$LDFLAGS" -o /out/worker ./cmd/worker \
    && go build -buildvcs=false -ldflags="$LDFLAGS" -o /out/queue-admin ./cmd/queue-admin \
    && go build -buildvcs=false -ldflags="$LDFLAGS" -o /out/newsletter ./cmd/newsletter

FROM debian:bookworm-slim

WORKDIR /app

RUN apt-get update && apt-get install -y ca-certificates && rm -rf /var/lib/apt/lists/*

COPY --from=builder /out/poke-api /out/dispatcher /out/worker /out/queue-admin /out/newsletter /app/

EXPOSE 8080

CMD ["/app/poke-api"]
