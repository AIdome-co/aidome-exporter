# The image GoReleaser publishes. It copies an already built binary, so build it
# with `make snapshot`, not `docker build .`.
FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab

ARG TARGETPLATFORM
COPY ${TARGETPLATFORM}/aidome-exporter /usr/bin/aidome-exporter

USER 65532:65532
EXPOSE 9877
HEALTHCHECK --interval=30s --timeout=10s CMD ["/usr/bin/aidome-exporter", "healthcheck"]
ENTRYPOINT ["/usr/bin/aidome-exporter"]
