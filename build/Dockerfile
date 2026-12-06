FROM golang:1.23-alpine AS build
WORKDIR /src
COPY build/go.mod ./build/go.mod
COPY build/go.sum ./build/go.sum
WORKDIR /src/build
RUN GOWORK=off go mod download
COPY build/ .
RUN CGO_ENABLED=0 GOWORK=off go build -o /out/build ./cmd/build
FROM alpine:3.21
RUN adduser -D -H app
COPY --from=build /out/build /build
USER app
EXPOSE 8082
ENTRYPOINT ["/build"]
