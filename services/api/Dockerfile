FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /pulse ./...

FROM alpine:3.20
RUN adduser -D -u 65532 pulse
USER 65532:65532
COPY --from=build /pulse /pulse
EXPOSE 8093
HEALTHCHECK --interval=30s --timeout=5s CMD wget -qO- http://127.0.0.1:8093/healthz || exit 1
ENTRYPOINT ["/pulse"]
