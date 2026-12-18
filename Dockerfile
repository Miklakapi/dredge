# Pinned by digest: the scanners run with access to the Docker socket.
FROM anchore/syft:v1.58.0@sha256:1be4f32a53fdf0e20751603b88a26853044648089a017cc5cad7f5778a9fda03 AS syft
FROM anchore/grype:v0.124.0@sha256:4a04a5aa499cf7b31034a7a64adc098d642ab35b76535db878503dfacf8e9a77 AS grype

# Built on the native platform, Go compiles for the others by itself.
FROM --platform=$BUILDPLATFORM golang:1.27.5-bookworm AS build
ARG TARGETOS TARGETARCH
ARG VERSION=devel
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath \
    -ldflags "-s -w -X github.com/Miklakapi/dredge/internal/version.releaseVersion=$VERSION" \
    -o /out/dredge ./cmd/dredge
RUN bash scripts/third-party-notices.sh ./cmd/dredge 'Syft and Grype' > /out/THIRD_PARTY_NOTICES.txt

FROM gcr.io/distroless/static-debian13@sha256:4c2cd1dee442c9a99924a378c7c126fac8fef14771579ef567c3f2bdd7a5122a
LABEL org.opencontainers.image.source=https://github.com/Miklakapi/dredge
COPY --from=syft /syft /usr/local/bin/syft
COPY --from=grype /grype /usr/local/bin/grype
COPY --from=build /out/dredge /usr/local/bin/dredge
COPY --from=build /out/THIRD_PARTY_NOTICES.txt /licenses/
COPY LICENSE /licenses/
# Kept in the volume, so the vulnerability database is not downloaded after every restart.
ENV GRYPE_DB_CACHE_DIR=/data/grype SYFT_CACHE_DIR=/data/syft
VOLUME /data
EXPOSE 8080
ENTRYPOINT ["dredge"]
