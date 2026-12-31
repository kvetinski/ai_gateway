FROM golang:1.26.10-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY migrations ./migrations
COPY evals ./evals
RUN CGO_ENABLED=0 go build -trimpath -o /out/ ./cmd/... && CGO_ENABLED=0 go build -trimpath -o /out/evaluate ./evals

FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=build /out/ /
COPY LICENSE /LICENSE
COPY examples/runbooks /examples/runbooks
COPY configs /configs
COPY evals/*.json /evals/
USER 65532:65532
ENTRYPOINT ["/gateway"]
