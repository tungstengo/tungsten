# The hosted demo. Build from the repository root, which holds go.work:
#   docker build -f examples/hotel/Dockerfile .
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X github.com/tungstengo/tungsten/admin.demoVersion=$(sh scripts/demo-version.sh)" -o /out/hotel ./examples/hotel

FROM alpine:3.25
# Not root: the app may write in /app, where each start makes its .env,
# database and uploaded photos, and nowhere else.
RUN adduser -D -H app && mkdir /app && chown app /app
WORKDIR /app
COPY --from=build /out/hotel /app/hotel
COPY examples/hotel/.env.example /app/.env.example
COPY examples/hotel/demo.sh /app/demo.sh
ENV APP_ENV=production APP_DEBUG=false TRUST_PROXY=true
USER app
ENTRYPOINT ["/bin/sh", "/app/demo.sh"]
