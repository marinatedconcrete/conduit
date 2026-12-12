FROM docker.io/library/golang:1.27.5@sha256:6fe2543c0b54c17b8b2f76b53fa15c6b4136bcf5bbb2f3f142546d688ca39ae8 AS builder
WORKDIR /src
COPY go.mod go.sum LICENSE ./
RUN go mod download
COPY cmd/ cmd/
COPY internal/ internal/
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -mod=readonly -trimpath -buildvcs=false -ldflags="-s -w" -o /conduit ./cmd/conduit

RUN go list -deps -f '{{if .Module}}{{.Module.Dir}}{{end}}' ./cmd/... > /modules && \
    sort -u /modules > /paths && \
    mkdir /licenses && cp /usr/local/go/LICENSE /licenses/Go && \
    while read -r path; do cp "$path/LICENSE" "/licenses/$(basename "$path")" || exit 1; done < /paths

FROM builder AS test-build
RUN CGO_ENABLED=0 go test -c -o /peer ./internal/gateway

FROM docker.io/library/busybox:1.37.0@sha256:66a6306db78bf2dbf3487f293aa8d6990d8e506fdffab9cc43fe422becf886e4 AS peer
COPY --from=test-build /peer /peer
USER 65532:65532
ENTRYPOINT ["/peer", "-test.run=^TestKind$", "-test.v", "-test.timeout=3m"]

FROM scratch
COPY --from=builder /licenses /licenses
LABEL org.opencontainers.image.source="https://github.com/marinatedconcrete/conduit"
COPY --from=builder /conduit /conduit
USER 65532:65532
ENTRYPOINT ["/conduit"]
