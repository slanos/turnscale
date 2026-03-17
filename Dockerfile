FROM golang:1.23-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /turnscale ./cmd/turnscale

FROM alpine:3.20
RUN apk add --no-cache ca-certificates
COPY --from=build /turnscale /usr/local/bin/turnscale
ENTRYPOINT ["turnscale"]
CMD ["-config", "/etc/turnscale/gateway.yaml"]
