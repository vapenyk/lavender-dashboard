# syntax=docker/dockerfile:1
FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS build
WORKDIR /src
ARG TARGETOS
ARG TARGETARCH
COPY go.mod go.sum ./
RUN go mod download
COPY backend ./backend
COPY frontend ./frontend
RUN apk add --no-cache hwdata-pci
RUN mkdir -p /data && touch /data/.keep && chown -R 65534:65534 /data
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /dashboard ./backend
FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /dashboard /dashboard
COPY --from=build /usr/share/hwdata/pci.ids /usr/share/hwdata/pci.ids
COPY --from=build --chown=65534:65534 /data /data
USER 65534:65534
EXPOSE 8090
ENTRYPOINT ["/dashboard"]
