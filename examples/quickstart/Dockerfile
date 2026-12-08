# Restoric hands-on lab: PostgreSQL 16 + pgBackRest + restoric in one image.
#
#   docker build -t restoric-lab -f examples/quickstart/Dockerfile .
#   docker run --rm -it --hostname restoric-lab restoric-lab
#
# Then follow docs/walkthrough.md, or run `lab.sh all`.

FROM golang:1.25-bookworm AS build
WORKDIR /src
COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -buildvcs=false -trimpath -o /out/restoric ./cmd/restoric

FROM ubuntu:24.04
RUN apt-get update \
 && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends \
      postgresql-16 pgbackrest ca-certificates less \
 && rm -rf /var/lib/apt/lists/*

ENV PATH=/usr/lib/postgresql/16/bin:$PATH \
    PGHOST=/tmp \
    REPO_PATH=/lab/repo \
    LAB=/lab

COPY --from=build /out/restoric /usr/local/bin/restoric
COPY scripts/drill-pgbackrest.sh scripts/drill-pgdump.sh /usr/local/bin/
COPY examples/quickstart/lab.sh /usr/local/bin/lab.sh
COPY examples/quickstart/ /lab/quickstart/
COPY examples/quickstart/pgbackrest.conf /etc/pgbackrest/pgbackrest.conf

RUN mkdir -p /lab/repo /lab/log /lab/lock \
 && chown -R postgres:postgres /lab /etc/pgbackrest \
 && chmod 755 /usr/local/bin/*

USER postgres
WORKDIR /lab
CMD ["bash", "-l"]
