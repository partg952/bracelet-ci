# Running BraceletCI with Docker Compose

The compose file runs the host side of BraceletCI: Redis, Postgres, the DB
service and the API (webhook receiver plus dashboard). Workers are not part of
it, because they belong on the machines that build jobs.

## What runs where

| Container     | What it is                            | Port |
| ------------- | ------------------------------------- | ---- |
| `api`         | `bracelet-ci serve`: webhooks, dashboard | 8080 |
| `db-service`  | `bracelet-db-service start`: Postgres access and SSE | 8081 |
| `postgres`    | job, project and log records          | 5432 |
| `redis`       | the job queue                         | 6379 |

The dashboard is served by `api` on 8080 but it calls the DB service directly
from the browser on 8081, so both ports have to be reachable from the machine
you browse from.

Redis runs with `--notify-keyspace-events Ex`. The API watches
`__keyevent@*__:expired` and re-queues a job when that job's heartbeat key
expires, which is how a job whose worker died gets picked up again; without the
flag the job sits on the queue forever. The API logs a warning at startup if
the flag is missing.

## Quick start

```sh
# 1. secrets, once. Three values are enough for the containers.
cat > .env <<EOF
WORKER_TOKEN=$(openssl rand -hex 32)
REDIS_PASSWORD=$(openssl rand -hex 24)
POSTGRES_PASSWORD=$(openssl rand -hex 16)
EOF

# 2. build the image and start the stack
docker compose up -d --build

# 3. watch it come up
docker compose ps
docker compose logs -f api
```

If you already ran `bracelet-ci init` on this machine, `~/.bracelet-ci/.env`
has the same three names plus the URLs, and `cp ~/.bracelet-ci/.env .` works
just as well. Keep the same file for both paths and the worker token stays the
same.

Then open <http://localhost:8080>. Postgres tables are created by the DB
service on first start; there is nothing to migrate by hand.

## Why the containers run `serve` and not `up`

`bracelet-ci up` starts Redis and Postgres through `docker compose`, then
launches the DB service as a child process, then runs the webhook server. That
is the right behaviour for a single machine with the binaries installed, and
it is unchanged.

Inside a container each of those is a separate container, so the image runs
`bracelet-ci serve`, which starts only the webhook and dashboard server and
expects Redis, Postgres and the DB service to already be up. `serve` does
nothing else.

## Workers

A worker needs the Docker socket, because every job runs as
`docker run --rm -v <workspace>:/workspace <image> sh -c <command>`, and it
needs `git` on PATH. Run it on the machine that should build jobs:

```sh
docker build --target worker -t braceletci-worker:local .

docker run --rm -it \
  -v /var/run/docker.sock:/var/run/docker.sock \
  -v braceletci-worker-config:/root/.bracelet-worker \
  braceletci-worker:local init http://<host-of-the-api>:8080 <WORKER_TOKEN>

docker run -d --name braceletci-worker \
  -v /var/run/docker.sock:/var/run/docker.sock \
  -v braceletci-worker-config:/root/.bracelet-worker \
  braceletci-worker:local start
```

`init` registers with the API and saves the Redis URL and DB service URL it
gets back into `/root/.bracelet-worker/config.yaml`, which is why the volume
is mounted on both runs. The URLs it receives are built from the host you
registered against, so register with the address other machines can reach, and
leave 6379 and 8081 published.

## Building the image

The image is a three-stage build: Node builds the React dashboard, Go builds
`bracelet-ci`, `bracelet-db-service` and `bracelet-worker`, and the runtime
image carries only the binaries it needs. The dashboard is compiled into the
API binary through `//go:embed frontend_dist`, so there is no separate web
server and no static files on disk. The repository tracks that directory only
with a `.gitkeep`, which is what lets `go build ./...` work on a clone without
Node; the image build replaces the directory contents with the compiled
dashboard.

`docker build --target app -t braceletci:local .` builds the host side;
`--target worker` builds the worker.

## Environment

| Variable           | Used by              | Meaning |
| ------------------ | -------------------- | ------- |
| `WORKER_TOKEN`     | api                  | the token a worker must present to register |
| `REDIS_PASSWORD`   | redis, api           | Redis password |
| `REDIS_URL`        | api                  | full Redis URL |
| `POSTGRES_PASSWORD`| postgres, db-service | Postgres password |
| `DATABASE_URL`     | db-service           | full Postgres DSN |
| `DB_SERVICE_URL`   | api                  | where the API reaches the DB service |

`bracelet-ci init` generates the three secrets plus `REDIS_URL` and
`DATABASE_URL`, so its `.env` can be used as the compose `.env` unchanged;
compose builds its own `REDIS_URL` and `DATABASE_URL` from the secrets and the
container hostnames, so the localhost URLs in that file are ignored.
