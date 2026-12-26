# syntax=docker/dockerfile:1

# ---- 1. dashboard -----------------------------------------------------------
# Vite build. Output lands in /src/frontend/dist and is copied into the Go
# source tree below, where //go:embed frontend_dist expects it.
FROM node:22-alpine AS frontend
WORKDIR /src/frontend
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci
COPY frontend/ ./
RUN npm run build

# ---- 2. Go binaries ---------------------------------------------------------
FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=frontend /src/frontend/dist ./cmd/bracelet-ci/frontend_dist
ENV CGO_ENABLED=0
RUN go build -trimpath -ldflags "-s -w" -o /out/bracelet-ci ./cmd/bracelet-ci \
 && go build -trimpath -ldflags "-s -w" -o /out/bracelet-db-service ./cmd/bracelet-DB-service \
 && go build -trimpath -ldflags "-s -w" -o /out/bracelet-worker ./cmd/bracelet-worker

# ---- 3. host side: API and DB service --------------------------------------
# Both binaries sit in the same directory, so `bracelet-ci up` finds the DB
# service next to itself as well as by name. The container runs `serve`, which
# only starts the webhook/dashboard server; Redis, Postgres and the DB service
# are separate containers.
FROM alpine:3.21 AS app
RUN apk add --no-cache ca-certificates tzdata \
 && adduser -D -u 10001 bracelet
COPY --from=build /out/bracelet-ci /out/bracelet-db-service /usr/local/bin/
USER bracelet
EXPOSE 8080 8081
CMD ["bracelet-ci", "serve"]

# ---- 4. worker --------------------------------------------------------------
# The worker shells out to git (clone/checkout) and to the docker CLI (one
# container per job), so it needs both and it needs the host docker socket
# mounted. It runs as root on purpose: the socket is root-owned, and a job
# container can reach the host anyway, so a non-root user would buy nothing.
FROM alpine:3.21 AS worker
RUN apk add --no-cache ca-certificates tzdata git docker-cli
COPY --from=build /out/bracelet-worker /usr/local/bin/
ENTRYPOINT ["bracelet-worker"]
