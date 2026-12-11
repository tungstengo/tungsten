# The hosted demo. Build from the repository root, which holds go.work:
#   docker build -f examples/gallery/Dockerfile .
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/gallery ./examples/gallery

FROM alpine:3.22
WORKDIR /app
COPY --from=build /out/gallery /app/gallery
COPY examples/gallery/.env.example /app/.env.example
COPY examples/gallery/demo.sh /app/demo.sh
ENV APP_ENV=production APP_DEBUG=false TRUST_PROXY=true
ENTRYPOINT ["/bin/sh", "/app/demo.sh"]
