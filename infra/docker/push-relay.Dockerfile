# syntax=docker/dockerfile:1
# Image for nexus-chat-push-relay. Build from the repository root:
#   docker build -f infra/docker/push-relay.Dockerfile .
FROM --platform=$BUILDPLATFORM golang:1.27.4-trixie@sha256:b54b2639de8c1bfe538ec5ffc45f29b1932235ac5f6d63c059853646677112d9 AS build
ARG TARGETOS
ARG TARGETARCH
# The relay's go.mod points at ../../libs/httpsignature, so the repository
# layout is kept under /src.
WORKDIR /src/apps/push-relay
ENV GOWORK=off CGO_ENABLED=0
COPY libs/httpsignature/ /src/libs/httpsignature/
COPY apps/push-relay/go.mod apps/push-relay/go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY apps/push-relay/ ./
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /out/nexus-chat-push-relay ./cmd/nexus-chat-push-relay

# The relay keeps no files, so it runs unprivileged from the start.
FROM gcr.io/distroless/static-debian13@sha256:4c2cd1dee442c9a99924a378c7c126fac8fef14771579ef567c3f2bdd7a5122a
COPY --from=build /out/nexus-chat-push-relay /nexus-chat-push-relay
USER 65532:65532
EXPOSE 8090
ENTRYPOINT ["/nexus-chat-push-relay"]
