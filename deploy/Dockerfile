# Builds the Teamflare console: the web app, then one Go binary that serves it.
# Run from the repository root:  docker build -f deploy/Dockerfile .

FROM oven/bun:1.3 AS web
WORKDIR /src/web
COPY web/package.json web/bun.lock ./
RUN bun install --frozen-lockfile
COPY web/ ./
COPY plugins/ /src/plugins/
RUN bun run i18n:check && bun run build

FROM golang:1.26-alpine AS server
ARG VERSION=dev
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/web/dist/ internal/webassets/dist/
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/teamflare ./cmd/teamflare \
 && mkdir -p /out/data

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=server /out/teamflare /teamflare
# The connection to Modelflare and the console's own secret key live here,
# encrypted; keep it on a volume so restarts stay connected.
COPY --from=server --chown=65532:65532 /out/data /data
ENV TEAMFLARE_ADDR=:8080 TEAMFLARE_DATA_DIR=/data
VOLUME /data
EXPOSE 8080
USER nonroot
ENTRYPOINT ["/teamflare"]
