FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /arvid ./cmd/arvid

FROM scratch
COPY --from=build /arvid /arvid
# The guard makes its socket here. A scratch image has no directories.
WORKDIR /run/arvid
ENTRYPOINT ["/arvid"]
