# The Ergon image (docs/09-repo-guard-rails.md section 9 step 6; docs/10-hosting-and-deploy.md).
# One binary, run several ways: serve (no arguments), migrate --force, queue:work, reverb:start.
# Every base is pinned by digest (E6); Dependabot proposes new digests.
# The root filesystem can be read-only: mount a writable volume at /app/storage.

# Front-end assets (vp build writes public/build). Runs on the build machine's platform.
FROM --platform=$BUILDPLATFORM node:26.15.1-trixie-slim@sha256:a74d637856659a6f5bb7e8e815a0c9c0be1901711ae0d0279c1e8a53e8d0c27e AS frontend
WORKDIR /src
# pnpm comes from a lock file (tools/pnpm), so npm ci checks its hash and Scorecard counts it pinned.
COPY tools/pnpm/package.json tools/pnpm/package-lock.json /opt/pnpm/
RUN npm ci --prefix /opt/pnpm --ignore-scripts --no-fund --no-audit
ENV PATH="/opt/pnpm/node_modules/.bin:$PATH"
COPY package.json pnpm-lock.yaml pnpm-workspace.yaml ./
RUN pnpm install --frozen-lockfile
COPY vite.config.ts tsconfig.json ./
COPY resources ./resources
COPY public ./public
RUN pnpm exec vp build

# The binary, cross-compiled for the target platform (CGO off, so it runs on a static base).
FROM --platform=$BUILDPLATFORM golang:1.27.5-trixie@sha256:0927a69e8e51ee2a7c8a9eebd81faf0dc9b363f3192a7e84f8c9b41635565f3c AS build
ARG TARGETOS
ARG TARGETARCH
ENV CGO_ENABLED=0 GOFLAGS=-mod=readonly GOTOOLCHAIN=local
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download && go mod verify
COPY . .
COPY --from=frontend /src/public/build ./public/build
RUN GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -buildvcs=false -ldflags="-s -w" -o /out/ergon .

# Runtime: distroless static, no shell, no package manager, user 65532 (nonroot).
FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5
WORKDIR /app
ENV APP_BASE_PATH=/app \
    APP_ENV=production \
    APP_DEBUG=false \
    LOG_CHANNEL=stderr \
    SERVER_HOST=0.0.0.0 \
    SERVER_PORT=8000 \
    PATH=/app:/usr/local/bin:/usr/bin:/bin
COPY --from=build /out/ergon /app/ergon
COPY --from=build /src/public /app/public
COPY --from=build --chown=65532:65532 /src/storage /app/storage
USER 65532:65532
EXPOSE 8000
# Probes belong to the orchestrator (/up on the web port; 10-hosting-and-deploy.md section 4).
HEALTHCHECK NONE
ENTRYPOINT ["/app/ergon"]
