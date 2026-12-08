# The gopdfrab CLI image, published to ghcr.io/voidrab/gopdfrab by GoReleaser
# (dockers_v2 in .goreleaser.yaml), which puts each platform's release binary
# at $TARGETPLATFORM/gopdfrab in the build context. Nothing is compiled here.
#
#	docker run --rm -v "$PWD:/work" ghcr.io/voidrab/gopdfrab verify /work
#
# The image runs as an unprivileged user. To write converted files into a
# mounted directory, run it as yourself: --user "$(id -u):$(id -g)".
FROM gcr.io/distroless/static-debian12:nonroot
ARG TARGETPLATFORM
COPY $TARGETPLATFORM/gopdfrab /usr/local/bin/gopdfrab
WORKDIR /work
ENTRYPOINT ["/usr/local/bin/gopdfrab"]
CMD ["help"]
