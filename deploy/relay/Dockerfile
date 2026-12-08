# Build only the relay. The fixed vendored modules preserve go.mod replacements;
# this target does not embed or download Orvo virtual-machine images.
FROM golang:1.26.10-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
COPY third_party ./third_party
COPY internal/relay ./internal/relay
COPY cmd/orvo-relay ./cmd/orvo-relay
RUN CGO_ENABLED=0 go build -mod=readonly -trimpath -ldflags="-s -w" -o /out/orvo-relay ./cmd/orvo-relay

FROM scratch
COPY --from=build /out/orvo-relay /orvo-relay
USER 65532:65532
EXPOSE 8787
ENTRYPOINT ["/orvo-relay"]
