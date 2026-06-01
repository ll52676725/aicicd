FROM golang:1.22-alpine AS builder

WORKDIR /build

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=1 GOOS=linux go build -o cicd-server ./cmd/server

FROM alpine:latest

RUN apk --no-cache add ca-certificates git openssh-client docker-cli

WORKDIR /app

COPY --from=builder /build/cicd-server .
COPY --from=builder /build/configs ./configs
COPY --from=builder /build/web/dist ./web/dist

RUN mkdir -p data/workspace data/artifacts data/logs

EXPOSE 8080

ENTRYPOINT ["./cicd-server"]
CMD ["--config", "configs/config.yaml"]
