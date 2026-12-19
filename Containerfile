FROM docker.io/library/golang:1.27.5@sha256:187ee4553ae5186379f8d809ee20c9d2936de4d3054a5deedc189ec6128be5f2 AS builder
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

FROM docker.io/library/busybox:1.38.0@sha256:f97baa533a26513c453a362be331a43eb60214302f449c16571b23cea141dce4 AS peer
COPY --from=test-build /peer /peer
USER 65532:65532
ENTRYPOINT ["/peer", "-test.run=^TestKind$", "-test.v", "-test.timeout=3m"]

FROM scratch
COPY --from=builder /licenses /licenses
LABEL org.opencontainers.image.source="https://github.com/marinatedconcrete/conduit"
COPY --from=builder /conduit /conduit
USER 65532:65532
ENTRYPOINT ["/conduit"]
