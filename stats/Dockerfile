FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS build

ARG TARGETOS TARGETARCH

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd cmd
COPY internal internal
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -tags timetzdata -ldflags "-s -w" -o /mirror-stats ./cmd/mirror-stats

FROM scratch

COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=build /mirror-stats /mirror-stats

USER 65534:65534

ENTRYPOINT ["/mirror-stats"]
