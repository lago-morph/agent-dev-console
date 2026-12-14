# Image of the Inbound Auth Proxy (docs/04 §3.17). Build from the repository
# root, sending only what the build needs as context:
#   tar -c go.mod go.sum pkg cmd/adc-inbound-proxy |
#     docker build -f cmd/adc-inbound-proxy/Dockerfile -t adc-inbound-proxy:dev -
# Build image = the Makefile's GO_IMAGE pin; runtime = distroless static,
# non-root.
FROM golang:1.27.5-bookworm@sha256:d4287285014a0f2664e06158c254c19ac707abbdc2120e66cf6a5b6b6d29ed8f AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY pkg/ pkg/
COPY cmd/adc-inbound-proxy/ cmd/adc-inbound-proxy/
RUN CGO_ENABLED=0 GOFLAGS=-buildvcs=false go build -trimpath -ldflags=-s -o /out/adc-inbound-proxy ./cmd/adc-inbound-proxy

FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab
COPY --from=build /out/adc-inbound-proxy /adc-inbound-proxy
USER 65532:65532
EXPOSE 8080 8081 9090
ENTRYPOINT ["/adc-inbound-proxy"]
