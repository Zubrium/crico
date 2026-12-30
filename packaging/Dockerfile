FROM golang:1.24 AS build
ARG VERSION=dev
WORKDIR /src
COPY cli/go.* ./
RUN go mod download
COPY cli/ .
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /crico ./presentation/crico
FROM scratch
COPY --from=build /crico /crico
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY LICENSE /LICENSE
ENTRYPOINT ["/crico"]
