FROM golang:1.23-alpine AS build
WORKDIR /src
COPY gateway/go.mod ./gateway/go.mod
COPY gateway/go.sum ./gateway/go.sum
WORKDIR /src/gateway
RUN GOWORK=off go mod download
COPY gateway/ .
RUN CGO_ENABLED=0 GOWORK=off go build -o /out/gateway ./cmd/gateway
FROM alpine:3.21
RUN adduser -D -H app
COPY --from=build /out/gateway /gateway
COPY docs/openapi/gateway.yaml /app/docs/openapi/gateway.yaml
USER app
EXPOSE 8080
ENTRYPOINT ["/gateway"]
