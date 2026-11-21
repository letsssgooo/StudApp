FROM golang:1.25.0-alpine3.22 AS build

WORKDIR /src
ENV CGO_ENABLED=0 GOTOOLCHAIN=local

COPY go.mod go.sum ./
RUN go mod download

COPY cmd/ ./cmd/
COPY internal/ ./internal/
RUN go build -trimpath -o /out/studapp ./cmd/studapp

FROM alpine:3.22.8

WORKDIR /app
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /out/studapp /usr/local/bin/studapp

USER 10001:10001
EXPOSE 8080
ENTRYPOINT ["studapp"]
