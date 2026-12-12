FROM docker.io/library/golang:1.27.5@sha256:6fe2543c0b54c17b8b2f76b53fa15c6b4136bcf5bbb2f3f142546d688ca39ae8 AS builder
WORKDIR /src
COPY go.mod go.sum LICENSE ./
RUN go mod download
COPY cmd/ cmd/
COPY internal/ internal/
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -mod=readonly -trimpath -buildvcs=false -ldflags="-s -w" -o /gateway ./cmd/wg-tcp-gateway

RUN go list -deps -f '{{if .Module}}{{.Module.Dir}}{{end}}' ./cmd/... > /modules && \
    sort -u /modules > /paths && \
    mkdir /licenses && cp /usr/local/go/LICENSE /licenses/Go && \
    while read -r path; do cp "$path/LICENSE" "/licenses/$(basename "$path")" || exit 1; done < /paths

FROM scratch
COPY --from=builder /licenses /licenses
LABEL org.opencontainers.image.source="https://github.com/marinatedconcrete/conduit"
COPY --from=builder /gateway /wg-tcp-gateway
USER 65532:65532
ENTRYPOINT ["/wg-tcp-gateway"]
