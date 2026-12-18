# Use the same CGO-free binaries published in the GitHub release.
FROM --platform=$BUILDPLATFORM alpine:3.22 AS files
RUN mkdir -p /payload/etc/ssl/certs && cp /etc/ssl/certs/ca-certificates.crt /payload/etc/ssl/certs/ \
    && mkdir -m 0700 /payload/data && chown 65532:65532 /payload/data

FROM scratch
ARG TARGETARCH
COPY --from=files /payload/ /
COPY --chmod=0555 dist/aura-linux-${TARGETARCH} /aura
USER 65532:65532
EXPOSE 18767
ENTRYPOINT ["/aura"]
CMD ["-listen", "0.0.0.0", "-port", "18767", "-host", "127.0.0.1:18767", "-data", "/data"]
