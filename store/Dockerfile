FROM golang:1.23-alpine AS build
WORKDIR /src
COPY store/go.mod ./store/go.mod
COPY store/go.sum ./store/go.sum
WORKDIR /src/store
RUN GOWORK=off go mod download
COPY store/ .
RUN CGO_ENABLED=0 GOWORK=off go build -o /out/store ./cmd/store
FROM alpine:3.21
RUN adduser -D -H app && mkdir -p /data/artifacts && chown app:app /data/artifacts
COPY --from=build /out/store /store
USER app
EXPOSE 8081
ENTRYPOINT ["/store"]
