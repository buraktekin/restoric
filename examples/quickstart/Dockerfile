# Restoric hands-on lab: PostgreSQL + pgBackRest + restoric in one image.
#
#   docker build -t restoric-lab -f examples/quickstart/Dockerfile .
#   docker run --rm -it --hostname restoric-lab restoric-lab
#
# Pick any PostgreSQL major from 14 to 19 (default 18):
#   docker build --build-arg PG_MAJOR=16 -t restoric-lab:16 -f examples/quickstart/Dockerfile .
#
# Then follow docs/walkthrough.md, or run `lab.sh all`.

FROM golang:1.25-bookworm AS build
WORKDIR /src
COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -buildvcs=false -trimpath -o /out/restoric ./cmd/restoric

FROM ubuntu:24.04
ARG PG_MAJOR=18
# PostgreSQL and pgBackRest come from the official PostgreSQL apt repository
# (apt.postgresql.org), so every major and a current pgBackRest are available.
RUN apt-get update \
 && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends ca-certificates curl gnupg \
 && install -d /usr/share/postgresql-common/pgdg \
 && curl -fsSL -o /usr/share/postgresql-common/pgdg/apt.postgresql.org.asc https://www.postgresql.org/media/keys/ACCC4CF8.asc \
 && echo "deb [signed-by=/usr/share/postgresql-common/pgdg/apt.postgresql.org.asc] https://apt.postgresql.org/pub/repos/apt noble-pgdg main" \
      > /etc/apt/sources.list.d/pgdg.list \
 && apt-get update \
 && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends \
      postgresql-${PG_MAJOR} pgbackrest less zstd \
 && rm -rf /var/lib/apt/lists/* \
 && pg_lsclusters -h | awk '{print $1" "$2}' | xargs -r -n2 pg_dropcluster --stop || true

ENV PG_MAJOR=${PG_MAJOR} \
    PATH=/usr/lib/postgresql/${PG_MAJOR}/bin:$PATH \
    PGHOST=/tmp \
    REPO_PATH=/lab/repo \
    LAB=/lab

COPY --from=build /out/restoric /usr/local/bin/restoric
COPY scripts/drill-pgbackrest.sh scripts/drill-pgdump.sh /usr/local/bin/
COPY examples/quickstart/lab.sh /usr/local/bin/lab.sh
COPY examples/quickstart/ /lab/quickstart/
COPY examples/quickstart/pgbackrest.conf /etc/pgbackrest/pgbackrest.conf

# The example snapshot manifests describe a cluster of this image's major.
RUN sed -i "s/\"pg_version\": \"16\"/\"pg_version\": \"${PG_MAJOR}\"/" /lab/quickstart/snapshots/*.json \
 && mkdir -p /lab/repo /lab/log /lab/lock \
 && chown -R postgres:postgres /lab /etc/pgbackrest \
 && chmod 755 /usr/local/bin/*

USER postgres
WORKDIR /lab
CMD ["bash", "-l"]
