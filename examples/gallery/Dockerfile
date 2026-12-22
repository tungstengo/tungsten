# The hosted demo. Build from the repository root, which holds go.work:
#   docker build -f examples/gallery/Dockerfile .
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X github.com/tungstengo/tungsten/admin.demoVersion=$(sh scripts/demo-version.sh)" -o /out/gallery ./examples/gallery

FROM alpine:3.25
# Not root: the app may write in /app, where each start makes its .env and
# database, and nowhere else.
RUN adduser -D -H app && mkdir /app && chown app /app
WORKDIR /app
COPY --from=build /out/gallery /app/gallery
COPY examples/gallery/.env.example /app/.env.example
COPY examples/gallery/demo.sh /app/demo.sh
ENV APP_ENV=production APP_DEBUG=false TRUST_PROXY=true
USER app
ENTRYPOINT ["/bin/sh", "/app/demo.sh"]
