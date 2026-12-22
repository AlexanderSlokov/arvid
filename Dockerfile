# The build stage runs on the platform of the builder and cross-compiles, so
# a multi-platform build does not need emulation.
FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS build
ARG TARGETOS TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /arvid ./cmd/arvid

FROM scratch
LABEL org.opencontainers.image.source="https://github.com/AlexanderSlokov/arvid" \
      org.opencontainers.image.description="Opens the load balancers of Kind clusters on the host and the LAN." \
      org.opencontainers.image.licenses="Apache-2.0"
COPY --from=build /arvid /arvid
# The guard makes its socket here. A scratch image has no directories.
WORKDIR /run/arvid
ENTRYPOINT ["/arvid"]
