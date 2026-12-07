FROM golang:1.25.12-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/bounting-api ./cmd/bounting-api

FROM alpine:3.22
RUN adduser -D -H -u 10001 app && apk add --no-cache ca-certificates wget
COPY --from=build /out/bounting-api /usr/local/bin/bounting-api
USER app
ENV BOUNTING_ADDR=:8091
EXPOSE 8091
HEALTHCHECK --interval=30s --timeout=3s --retries=3 CMD wget -qO- http://127.0.0.1:8091/api/healthz >/dev/null || exit 1
ENTRYPOINT ["bounting-api"]
