# SPDX-License-Identifier: Apache-2.0
# One hosted seller (DESIGN.md 5). Build from the repository root:
#   docker build --no-cache --build-arg DEMO_SHA=$(git rev-parse HEAD) -f examples/ard/hosted/Dockerfile -t ard-hosted .
# --no-cache so that every build downloads and checks the release set's files again.
# or on Cloud Build: see cloudbuild.yaml.
# The image holds no key, no seed and no state: those come from the private bucket at run time.

# The base image comes from mirror.gcr.io, not Docker Hub, whose anonymous pulls CI hits 429/401 on (evidencebook#2023).
FROM mirror.gcr.io/library/python:3.12-slim
RUN apt-get update && apt-get install -y --no-install-recommends curl git ca-certificates jq coreutils && rm -rf /var/lib/apt/lists/*
RUN useradd --create-home --uid 10001 ard && mkdir -p /srv/ard /app && chown ard /srv/ard
COPY examples/release-set.pin /app/examples/release-set.pin
COPY examples/ard/release_set.sh /app/examples/ard/release_set.sh
COPY examples/ard/hosted/install_release.sh /tmp/install_release.sh
# capsulectl, its book and deal plugins and capsule-engine (the seller's admission decision is its): the release set
# examples/release-set.pin names (evidencebook-skills#1150), each file checked against its digest in the set; and the
# Goose reference the demo imports, at the set's evidencebook commit.
ARG DEMO_SHA=unknown
USER ard
RUN DEMO_SHA=$DEMO_SHA bash /tmp/install_release.sh /app
USER root
COPY examples/ard/hosted/requirements.txt /tmp/requirements.txt
RUN pip install --no-cache-dir -r /tmp/requirements.txt
COPY . /app
RUN rm -rf /app/.git && chown -R ard /app
USER ard
ENV HOME=/home/ard PATH=/home/ard/.local/bin:$PATH ARD_EVIDENCEBOOK=/home/ard/evidencebook \
    CAPSULECTL_DEAL=/home/ard/.local/lib/capsulectl/plugins/capsulectl-deal CAPSULE_ENGINE=/home/ard/.local/bin/capsule-engine \
    ARD_HOSTED_ROOT=/srv/ard ARD_HOSTED_BUILD_FILE=/home/ard/ard-hosted-build ARD_DNSAID=off PYTHONUNBUFFERED=1
WORKDIR /app/examples/ard
ENTRYPOINT ["python", "hosted/server.py"]
