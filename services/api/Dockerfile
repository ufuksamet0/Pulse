FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/api .
FROM alpine:3.23
RUN apk add --no-cache ca-certificates wget
RUN addgroup -g 10001 app && adduser -D -u 10001 -G app app && mkdir -p /data /work && chown -R app:app /data /work
COPY --from=build /out/api /api
USER app
EXPOSE 8093
HEALTHCHECK --interval=15s --timeout=5s CMD wget -qO- http://127.0.0.1:8093/healthz || exit 1
ENTRYPOINT ["/api"]
