# Telegram bot image. The token is passed when the container starts, never built in:
#
#   docker build -t trend-analyzer-bot .
#   docker run -d --name trend-analyzer-bot --restart unless-stopped \
#     -e TELEGRAM_BOT_TOKEN=<token from @BotFather> \
#     -v trend-analyzer-bot-data:/data \
#     trend-analyzer-bot

FROM golang:1.27.3-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY src ./src
RUN CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o /telegram_bot ./cmd/telegram_bot

FROM alpine:3.23
# The bot calls Telegram over HTTPS, so it needs CA certificates.
RUN apk add --no-cache ca-certificates \
 && adduser -D -H -u 10001 bot \
 && mkdir /data \
 && chown bot:bot /data
COPY --from=build /telegram_bot /usr/local/bin/telegram_bot

ENV TELEGRAM_WEB_APP_URL=https://trend-analyzer.pages.dev \
    TELEGRAM_DB_FILE=/data/telegram.db \
    REPORTS_DIR=/reports

USER bot
# Subscribers live here. Without a named volume or bind mount they are lost with the container.
VOLUME /data
ENTRYPOINT ["telegram_bot"]
