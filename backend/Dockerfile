# Backend Dockerfile
FROM golang:1.25-alpine AS builder

RUN apk add --no-cache gcc musl-dev sqlite-dev

WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=1 GOOS=linux go build -a -installsuffix cgo -o server ./cmd/server

FROM alpine:latest
RUN apk add --no-cache ca-certificates sqlite-libs
WORKDIR /app

COPY --from=builder /app/server .
COPY --from=builder /app/pkg/db/migrations ./pkg/db/migrations

RUN mkdir -p data uploads

ENV DB_PATH=data/socialnetwork.db
ENV MIGRATIONS_PATH=pkg/db/migrations/sqlite
ENV PORT=8080

EXPOSE 8080

CMD ["./server"]
