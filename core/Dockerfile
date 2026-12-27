# syntax=docker/dockerfile:1
# Build from agent-nexus repository root:
#   docker build -f core/Dockerfile -t anx-core:local .
FROM golang:1.23-bookworm AS builder
WORKDIR /src
COPY core/go.mod core/go.sum ./core/
COPY tests/channels/go.mod ./tests/channels/go.mod
COPY contracts/visualreport/go.mod ./contracts/visualreport/go.mod
COPY contracts/gen/go/go.mod ./contracts/gen/go/go.mod
COPY contracts/markdownhygiene/go.mod ./contracts/markdownhygiene/go.mod
COPY contracts/reviewlinks/go.mod ./contracts/reviewlinks/go.mod
COPY contracts/askrules/go.mod ./contracts/askrules/go.mod
COPY contracts/safehttp/go.mod ./contracts/safehttp/go.mod
RUN cd core && go mod download
COPY contracts ./contracts
COPY core ./core
WORKDIR /src/core
ENV CGO_ENABLED=0
RUN go build -trimpath -ldflags="-s -w" -o /anx-core ./cmd/anx-core
RUN go build -trimpath -ldflags="-s -w" -o /anx-access-reclaim ./cmd/anx-access-reclaim
RUN go build -trimpath -ldflags="-s -w" -o /anx-sqlite-compact ./cmd/anx-sqlite-compact

FROM gcr.io/distroless/static-debian12
COPY --from=builder /anx-core /usr/local/bin/anx-core
COPY --from=builder /anx-access-reclaim /usr/local/bin/anx-access-reclaim
COPY --from=builder /anx-sqlite-compact /usr/local/bin/anx-sqlite-compact
COPY --from=builder /src/contracts/anx-schema.yaml /etc/anx/anx-schema.yaml
COPY --from=builder /src/contracts/gen/meta/commands.json /etc/anx/meta/commands.json
ENV ANX_SCHEMA_PATH=/etc/anx/anx-schema.yaml
ENV ANX_META_COMMANDS_PATH=/etc/anx/meta/commands.json
VOLUME ["/state"]
USER 10001:10001
HEALTHCHECK --interval=30s --timeout=5s --start-period=15m --retries=3 \
  CMD ["/usr/local/bin/anx-core", "healthcheck"]
ENTRYPOINT ["/usr/local/bin/anx-core"]
