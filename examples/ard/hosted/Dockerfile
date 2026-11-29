# SPDX-License-Identifier: Apache-2.0
# One hosted seller (DESIGN.md 5). Build from the repository root:
#   docker build --no-cache --build-arg DEMO_SHA=$(git rev-parse HEAD) -f demo/ard/hosted/Dockerfile -t ard-hosted .
# --no-cache is required: the layers that resolve the latest releases have unchanged inputs when a release ships, so a cache
# would rebuild the old ones.
# or on Cloud Build: see cloudbuild.yaml.
# The image holds no key, no seed and no state: those come from the private bucket at run time.

# capsule-engine at its newest go/vX.Y.Z tag (the seller's admission decision is its), built from source as setup.sh does.
# capsule-engine's go.mod asks for Go 1.27 today; GOTOOLCHAIN=auto fetches whatever newer toolchain a later tag asks for.
FROM golang:1.27 AS engine
ENV GOTOOLCHAIN=auto
RUN apt-get update && apt-get install -y --no-install-recommends git ca-certificates && rm -rf /var/lib/apt/lists/*
COPY scripts/latest_release.sh /latest_release.sh
RUN set -eu; . /latest_release.sh; resolve_latest_engine; \
    git clone -q "$ORG/capsule-engine" /src && git -C /src checkout -q --detach "$CAPSULE_ENGINE_COMMIT" \
    && (cd /src/go && CGO_ENABLED=0 go build -o /capsule-engine ./cmd/capsule-engine) \
    && printf 'capsule-engine: %s %s\n' "$CAPSULE_ENGINE_TAG" "$CAPSULE_ENGINE_COMMIT" > /engine-build

FROM python:3.12-slim
RUN apt-get update && apt-get install -y --no-install-recommends curl git ca-certificates jq coreutils && rm -rf /var/lib/apt/lists/*
RUN useradd --create-home --uid 10001 ard && mkdir -p /srv/ard /app && chown ard /srv/ard
COPY --from=engine /capsule-engine /usr/local/bin/capsule-engine
COPY --from=engine /engine-build /tmp/engine-build
COPY scripts/latest_release.sh /app/scripts/latest_release.sh
COPY demo/ard/hosted/install_release.sh /tmp/install_release.sh
# capsulectl and its book and deal plugins: the latest published release (the one setup.sh installs for a guest), checked
# against the release's SHA256SUMS; the Goose reference the demo imports, at the evidencebook commit of that release.
ARG DEMO_SHA=unknown
USER ard
RUN DEMO_SHA=$DEMO_SHA bash /tmp/install_release.sh /app/scripts/latest_release.sh /tmp/engine-build
USER root
COPY demo/ard/hosted/requirements.txt /tmp/requirements.txt
RUN pip install --no-cache-dir -r /tmp/requirements.txt
COPY . /app
RUN rm -rf /app/.git && chown -R ard /app
USER ard
ENV HOME=/home/ard PATH=/home/ard/.local/bin:$PATH ARD_EVIDENCEBOOK=/home/ard/evidencebook \
    CAPSULECTL_DEAL=/home/ard/.local/lib/capsulectl/plugins/capsulectl-deal CAPSULE_ENGINE=/usr/local/bin/capsule-engine \
    ARD_HOSTED_ROOT=/srv/ard ARD_HOSTED_BUILD_FILE=/home/ard/ard-hosted-build ARD_DNSAID=off PYTHONUNBUFFERED=1
WORKDIR /app/demo/ard
ENTRYPOINT ["python", "hosted/server.py"]
