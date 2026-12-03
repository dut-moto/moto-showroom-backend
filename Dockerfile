FROM golang:1.26-alpine3.23 AS build

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

COPY cmd/ cmd/
COPY db/ db/
COPY internal/ internal/
RUN CGO_ENABLED=0 go build -trimpath -o /out/motoshowroom ./cmd/server

FROM alpine:3.23

RUN apk add --no-cache ca-certificates \
    && mkdir -p /app/media \
    && chown 10001:10001 /app/media
WORKDIR /app
COPY --from=build /out/motoshowroom /usr/local/bin/motoshowroom

ENV HTTP_ADDR=0.0.0.0:8080 MEDIA_DIR=/app/media GIN_MODE=release
USER 10001:10001
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/motoshowroom"]
