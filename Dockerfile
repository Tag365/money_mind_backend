# Stage 1: compile. The Go toolchain image is big, but only the binary leaves it.
FROM golang:1.27 AS build
WORKDIR /src
# Download modules first so this layer stays cached until go.mod/go.sum change.
COPY go.mod go.sum ./
RUN go mod download
COPY . .
# CGO_ENABLED=0 gives a static binary that runs without a C library.
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /api ./cmd/api

# Stage 2: run. distroless/static has no shell or package manager, only what
# a static binary needs, and runs as a non-root user.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /api /api
EXPOSE 8080
ENTRYPOINT ["/api"]
