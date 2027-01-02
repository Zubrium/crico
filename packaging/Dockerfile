FROM golang:1.24 AS build
ARG VERSION=dev
WORKDIR /src
COPY cli/go.* ./
RUN go mod download
COPY cli/ .
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /crico ./presentation/crico
FROM scratch
ARG VERSION=dev
LABEL org.opencontainers.image.source="https://github.com/Zubrium/crico" \
      org.opencontainers.image.version="$VERSION"
COPY --from=build /crico /crico
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY LICENSE /LICENSE
ENTRYPOINT ["/crico"]
