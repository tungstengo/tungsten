# The hosted demo of the full panel. Build from the repository root, which
# holds go.work:
#   docker build -f demo-app/Dockerfile .
FROM node:24-alpine AS assets
WORKDIR /src/demo-app
COPY demo-app/package.json demo-app/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY demo-app/ ./
RUN npm run build

FROM golang:1.27-alpine AS build
WORKDIR /src
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X github.com/tungstengo/tungsten/admin.demoVersion=$(sh scripts/demo-version.sh)" -o /out/app ./demo-app

FROM alpine:3.25
# Not root: the app may write in /app, where each start makes its .env and
# database, and nowhere else.
RUN adduser -D -H app && mkdir /app && chown app /app
WORKDIR /app
COPY --from=build /out/app /app/app
COPY --from=assets /src/demo-app/public /app/public
COPY demo-app/.env.example /app/.env.example
COPY demo-app/demo.sh /app/demo.sh
ENV APP_ENV=production APP_DEBUG=false TRUST_PROXY=true MAIL_MAILER=log
USER app
ENTRYPOINT ["/bin/sh", "/app/demo.sh"]
