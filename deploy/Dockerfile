# The image of the engine and of the router: our two programs and nothing else.
# From scratch, so that nothing is inside that we did not build. The model is not
# in it: it is large, and its folder is mounted into the node and from there into
# the Pod, read only. The build context is a folder with the two programs, built
# for Linux on the node's type of processor, with CGO_ENABLED=0.
FROM scratch
COPY engine /engine
COPY router /router
