# syntax=docker/dockerfile:1
FROM golang:1.26-alpine AS builder

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/vblog ./cmd/server

FROM alpine:3.22
RUN addgroup -S vblog && adduser -S -G vblog vblog
WORKDIR /app
COPY --from=builder /out/vblog /usr/local/bin/vblog
COPY configs/config.json /app/configs/config.json

USER vblog
EXPOSE 8081
HEALTHCHECK --interval=15s --timeout=3s --retries=3 \
  CMD wget -q -O - http://127.0.0.1:8081/healthz || exit 1
ENTRYPOINT ["/usr/local/bin/vblog"]
CMD ["-config", "/app/configs/config.json"]
