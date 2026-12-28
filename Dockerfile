# --- build -------------------------------------------------------------------
# runs on the builder's own platform and cross-compiles for the target's (go-image.yml, ci-templates).
# The digests are updated by Renovate.
FROM --platform=$BUILDPLATFORM golang:1.27-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS build
WORKDIR /src
COPY go.* VERSION ./
RUN go mod download
COPY *.go ./
ARG BUILD=dev
ARG TARGETOS TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w -X main.build=${BUILD}" -o /vigia-mcp .

# --- runtime -----------------------------------------------------------------
# distroless static: no shell, ca-certs and a nonroot user. No port and no HEALTHCHECK: the agent
# starts it, talks over stdin and stdout, and it ends with the agent.
FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab
COPY --from=build /vigia-mcp /vigia-mcp
USER 65532:65532
ENTRYPOINT ["/vigia-mcp"]
