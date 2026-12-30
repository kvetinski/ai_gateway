FROM golang:1.26.10-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /gateway ./cmd/gateway && CGO_ENABLED=0 go build -trimpath -o /mock ./cmd/mock-provider

FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=build /gateway /gateway
COPY --from=build /mock /mock
COPY configs /configs
USER 65532:65532
ENTRYPOINT ["/gateway"]
