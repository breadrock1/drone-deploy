FROM golang:1.25-alpine AS builder

RUN apk update && apk add --no-cache gcc libc-dev make mdbook

WORKDIR /app

COPY . .

RUN go mod download && make gen-docs && make build


FROM alpine:latest

WORKDIR /app

COPY --from=builder /app/bin /app/bin
COPY --from=builder /app/configs /app/configs
COPY --from=builder /app/static /app/static

EXPOSE 8080

ENTRYPOINT [ "/app/bin/deploy-server" ]
