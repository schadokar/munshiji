FROM golang:1.27 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -ldflags "-X github.com/schadokar/munshiji/internal/version.Version=${VERSION}" -o /munshiji ./cmd/munshiji
RUN mkdir /data

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /munshiji /munshiji
# Pre-create /data owned by nonroot so a fresh volume is writable.
COPY --from=build --chown=nonroot:nonroot /data /data
# Inside the container only (and no browser to open there); compose publishes it on 127.0.0.1.
ENV MUNSHIJI_ADDR=0.0.0.0:7070 MUNSHIJI_DATA_DIR=/data MUNSHIJI_NO_BROWSER=1
VOLUME /data
EXPOSE 7070
ENTRYPOINT ["/munshiji", "serve"]
