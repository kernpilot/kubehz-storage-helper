FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS builder
WORKDIR /src
COPY go.mod main.go ./
COPY spacestorage/ spacestorage/
ARG TARGETARCH
RUN --network=none CGO_ENABLED=0 GOOS=linux GOARCH=$TARGETARCH go build -mod=readonly -trimpath -o /space-storage .
FROM scratch
COPY --from=builder /space-storage /space-storage
ENTRYPOINT ["/space-storage"]
