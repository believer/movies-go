# The go directive in go.mod, passed by the release workflow, so production
# builds with the Go that CI tests with
ARG GO_VERSION

# Build
FROM golang:${GO_VERSION}-alpine AS build

WORKDIR /app

# Download modules in a layer of their own, cached until go.mod or go.sum
# changes
COPY go.mod go.sum ./
RUN go mod download && go mod verify

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -buildvcs=false -o movies

# The commands in cmd, such as sync-lists, so make prod-sync runs them beside
# the database. They embed the files they sync.
RUN CGO_ENABLED=0 GOOS=linux go build -buildvcs=false -o bin/ ./cmd/...

# App. The binary embeds the migrations and the stylesheet sources, and templ
# compiles the views into Go, so only public/ is read from disk. Pinned, so
# the image the PR checks test is the one production runs; Dependabot raises
# the version.
FROM alpine:3.25 AS deploy

# The app only reads /app, so it runs as a user without a password, home or
# write access to it
RUN adduser -D -H -s /sbin/nologin movies

WORKDIR /app
COPY --from=build /app/public /app/public
COPY --from=build /app/movies /app
COPY --from=build /app/bin /app/bin

USER movies

CMD ["/app/movies"]
