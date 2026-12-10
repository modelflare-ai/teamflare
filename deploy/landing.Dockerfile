# Builds the website (landing/) to static files.
# Run from the repository root:
#   docker build -f deploy/landing.Dockerfile --output type=local,dest=<dir> landing

FROM oven/bun:1.3 AS build
WORKDIR /src
COPY package.json bun.lock ./
RUN bun install --frozen-lockfile
COPY . .
RUN bun run build

FROM scratch
COPY --from=build /src/dist/ /
