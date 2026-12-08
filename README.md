<p align="center">
  <img src="docs/assets/hero.svg" alt="Restoric: can this PostgreSQL backup be restored with confidence?" width="900">
</p>

<p align="center">
  <a href="https://github.com/buraktekin/restoric/actions/workflows/ci.yml"><img src="https://github.com/buraktekin/restoric/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <img src="https://img.shields.io/badge/tested%20on-PostgreSQL%2014%E2%80%9319%20%C2%B7%20pgBackRest%202.60-336791?logo=postgresql&logoColor=white" alt="Tested on PostgreSQL 14 to 19 and pgBackRest 2.60">
  <img src="https://img.shields.io/badge/Go-1.25%2B-00ADD8?logo=go&logoColor=white" alt="Go 1.25+">
  <img src="https://img.shields.io/badge/status-v0.0.1%20MVP-d58cff" alt="v0.0.1 MVP">
  <img src="https://img.shields.io/badge/license-Apache--2.0-blue" alt="Apache-2.0">
</p>

<p align="center">
  <b><a href="docs/walkthrough.md">Hands-on walkthrough</a></b> ·
  <a href="#try-it-in-5-minutes">Try it</a> ·
  <a href="#what-it-catches">What it catches</a> ·
  <a href="docs/usage.md">Rule reference</a> ·
  <a href="docs/limitations.md">Limitations</a>
</p>

---

## The problem in one paragraph

Your backup job prints **success** every night. That only means files were
written somewhere. It doesn't tell you whether a WAL file went missing last
Tuesday, whether a byte rotted in object storage, whether the dump got cut
off when the disk filled up, or whether the roles your tables need exist on a
fresh server. You usually find out **during the incident**, when you need the
restore most.

**Restoric answers one question before that happens:** *can this backup be
restored, and how sure are we?* It reads your backups (never writes to them),
checks them against explicit rules, and gives a verdict with a confidence
level and the evidence behind every line.

<p align="center">
  <img src="docs/assets/assess-ready.svg" alt="restoric assess: READY at 99.5% with every check listed" width="900">
</p>

## Honest confidence, not a green tick

Restoric never claims more than it can prove. Confidence climbs one level at
a time, and **a level only counts when every check at and below it passes**:

<p align="center">
  <img src="docs/assets/levels.svg" alt="Assurance levels L1 to L5 with confidence ceilings 50%, 80%, 90%, 97%, 99.5%" width="900">
</p>

Reading files and metadata can get a backup to **90%** at most. Corrupt
pages, missing extensions or permission problems only show up when you
actually restore. So the last two levels need a **restore drill**: a separate
job restores the backup into a sandbox, validates the data, and hands
Restoric a signed record. Restoric itself stays strictly read-only.

## What it catches

Every scenario below was produced in the [lab](docs/walkthrough.md) on a
backup that `pgbackrest info` still reported as `status: ok`.

<p align="center">
  <img src="docs/assets/wal-gap.svg" alt="One missing WAL segment drops the verdict to 50%, even with a valid drill" width="900">
</p>

| You do this | Restoric says | Rule |
| --- | --- | --- |
| One archived WAL file disappears | **50%** · WAL gap: recovery past it is impossible | `P04` |
| A WAL file from another cluster lands in the archive | **50%** · system identifier mismatch | `P07` |
| The WAL needed to make the backup consistent is missing | **50%** · the backup can never become consistent | `P03` |
| One byte flips inside a backed-up file | **80%** · names the corrupted file | `P02` |
| A WAL segment's content changes | **80%** · SHA1 mismatch | `P08` |
| `pg_dump` output gets truncated | **50–80%** · missing footer / unreadable data | `L01` `L05` |
| The dump needs roles you didn't back up | **50%** · `OWNER TO` will fail on a new server | `L02` |
| The dump needs an extension the restore host lacks | **80%** · names the extension | `L04` |
| Snapshot of the data volume but not `pg_wal` | **50%** · volumes missing from set | `S01` |
| Volumes snapshotted seconds apart, no consistency group | **50%** · not one consistent point | `S02` |
| The restore host has the wrong PostgreSQL major | **80%** · binaries unavailable | `F04` |
| A drill record is edited, stale, or for another backup | drill ignored, stays at **90%** | `F05` |
| A drill restore fails (e.g. missing roles) | **90%** · restore not proven | `F05a` |

<p align="center">
  <img src="docs/assets/breakage.svg" alt="Several broken backups and their verdicts" width="900">
</p>

## Try it in 5 minutes

All you need is Docker. The lab image contains PostgreSQL (any major from 14
to 19, default 18), pgBackRest, Restoric and a sample shop database. It's
disposable and touches nothing on your machine.

```sh
git clone https://github.com/buraktekin/restoric.git && cd restoric
docker build -t restoric-lab -f examples/quickstart/Dockerfile .
# or pick your version: docker build --build-arg PG_MAJOR=15 -t restoric-lab ...
docker run --rm -it --hostname restoric-lab restoric-lab

# inside the container:
lab.sh all        # sets up the database, backs it up, assesses, drills, breaks things
```

Then follow the **[hands-on walkthrough](docs/walkthrough.md)**. It runs the
same steps one command at a time and explains what each output means.

## How it works

```mermaid
flowchart LR
    subgraph sources["Your backups (read-only)"]
        A[pgBackRest repository]
        B[pg_dump files]
        C[Snapshot sets]
    end
    D[Restore drill<br/>sandbox restore + amcheck<br/>+ full read + your checks]
    A & B & C --> E[Collectors<br/>evidence with SHA-256 IDs]
    D -- signed record --> E
    E --> F[Rule engine<br/>pure, deterministic]
    F --> G{{READY / NOT_READY<br/>confidence · level · gaps}}
    G --> H[text report]
    G --> I[JSON report<br/>exit code 0 / 1]
```

- **Collectors** gather facts: manifests, checksums, WAL listings, dump
  headers, snapshot metadata, PostgreSQL versions on the restore host.
- **Rules** turn facts into `PASS`, `FAIL` or `??`. Unknown is never treated
  as a pass.
- **The engine** is a pure function of evidence, rules and time. Same inputs,
  byte-identical report. `--save-evidence` + `restoric replay` gives auditors
  the exact basis of any past verdict.

## Use it on your own backups

```sh
make build    # needs Go 1.25+, produces bin/restoric

# pgBackRest
bin/restoric assess pgbackrest --repo /var/lib/pgbackrest --stanza main \
  --config /etc/pgbackrest/pgbackrest.conf

# pg_dump (+ roles, + optional app.dump.sha256 next to it)
bin/restoric assess dump --file app.dump --globals globals.sql

# Snapshots: Restoric manifest, or CloudNativePG VolumeSnapshots
bin/restoric assess snapshot --manifest snapshotset.json
kubectl get volumesnapshot -o json > vs.json
bin/restoric assess snapshot --k8s vs.json --backup pg-main-20261207 \
  --method backup_api --pg-version 16 --expect-roles data,wal
```

### Reaching READY: add a drill

```sh
export RESTORIC_DRILL_KEY=...            # from your secret store; same key for drill and assess
REPO_PATH=/var/lib/pgbackrest CHECKS_SQL=checks.sql CHECKS_DB=app \
  scripts/drill-pgbackrest.sh main > drill.json
bin/restoric assess pgbackrest --repo /var/lib/pgbackrest --stanza main \
  --config /etc/pgbackrest/pgbackrest.conf --drill drill.json
```

`checks.sql` holds one query per line, each must return `t`, for example
`select count(*) > 0 from orders`. Run drills on a separate machine.

### In cron or CI

Exit codes: **`0`** READY · **`1`** NOT_READY · **`2`** error.

```cron
# nightly: assess the latest backup with the most recent drill record
30 4 * * *  restoric assess pgbackrest --repo /var/lib/pgbackrest --stanza main --config /etc/pgbackrest/pgbackrest.conf --drill /var/lib/restoric/drill.json --format json > /var/lib/restoric/report.json || alert-oncall
# weekly: prove a restore (RESTORIC_DRILL_KEY must be set for both jobs, e.g. in the crontab environment)
0 3 * * 0   REPO_PATH=/var/lib/pgbackrest drill-pgbackrest.sh main > /var/lib/restoric/drill.json
```

```yaml
# Example: .github/workflows/restore-readiness.yml on a self-hosted runner that can read the repository
on:
  schedule: [{ cron: "30 4 * * *" }]
jobs:
  assess:
    runs-on: [self-hosted, backup-reader]
    steps:
      - run: |
          restoric assess pgbackrest --repo /var/lib/pgbackrest --stanza main \
            --config /etc/pgbackrest/pgbackrest.conf --drill /var/lib/restoric/drill.json \
            --save-evidence evidence.json
      - uses: actions/upload-artifact@v4
        if: always()
        with: { name: restore-evidence, path: evidence.json }
```

## Status and tested versions

**v0.0.1** is a working MVP. Every pull request, every push to `main` and a
nightly run test it against **real** PostgreSQL and pgBackRest:

| | |
| --- | --- |
| PostgreSQL | **14, 15, 16, 17, 18, 19**, the latest minor of each from apt.postgresql.org |
| pgBackRest | 2.60, the current release from apt.postgresql.org |
| Per version | all 12 walkthrough steps + 58 end-to-end assertions (exit code, level and the exact rule) |
| Unit tests | every rule's pass/fail/unknown outcome, collectors, CLI, golden reports; ≥ 90% coverage (currently 94%) with the race detector |
| Fuzzing | 6 parsers that read untrusted input (WAL names, LSNs, pgBackRest INI, dumps, drill records, snapshot manifests) |

PostgreSQL 13 and older are past their community end of life and are not
tested.

| Backup family | Source | Without drill | With signed drill |
| --- | --- | --- | --- |
| Physical | pgBackRest repository on a local/POSIX path | up to 90% | 99.5% |
| Logical | `pg_dump` custom, tar or plain SQL (+ `.sha256` sidecar) | up to 90% | 99.5% |
| Logical | `pg_dump` directory format | up to 80% (no checksum sidecar yet) | 80% |
| Snapshot | Restoric manifest or CloudNativePG `VolumeSnapshot` JSON | up to 90% | 99.5% (no drill runner yet) |

Not yet: S3/GCS/Azure repositories, encrypted pgBackRest repositories,
repository bundling, checksum verification of lz4/zstd-compressed WAL
(reported as unknown, never as corrupt), WAL-G and Barman, assessment across
timeline switches. See [limitations](docs/limitations.md).

## Documentation

| | |
| --- | --- |
| [Walkthrough](docs/walkthrough.md) | Set up a database, back it up, assess, drill, break things |
| [Usage](docs/usage.md) | Every command, flag and rule |
| [Limitations](docs/limitations.md) | What v0.0.1 can't see yet |
| [Architecture](docs/architecture/overview.md) | Recovery points, failure modes, pipeline |
| [ADRs](docs/adr) | Why assess recovery points; the confidence model; drill evidence |

## Development

```sh
make check                  # gofmt check, vet, golangci-lint, tests + coverage gate (90%)
make fuzz FUZZTIME=30s      # every fuzz target
make golden-update          # after an intended change to report output
make lab-test PG=17         # Docker: walkthrough + e2e lab for one PostgreSQL major
sudo scripts/e2e-lab.sh     # e2e lab on this Linux host (needs PostgreSQL, pgbackrest, zstd)
```

CI publishes one aggregate check, **`ci-ok`**, that is green only when every
job passed (Go checks, fuzzing, and PostgreSQL 14–19). Make that the required
status check in your branch ruleset; it keeps working when the version matrix
changes.

Screenshots in `docs/assets` are generated from real runs: inside the lab,
`scripts/screenshots/capture.sh OUT` captures the output, then
`python3 scripts/screenshots/ansi2svg.py OUT docs/assets` and
`python3 scripts/screenshots/art.py docs/assets` render the images. The
current screenshots were taken on PostgreSQL 16.

Repository layout: `cmd/restoric` (CLI), `internal/assessment` (evidence,
rules, engine, reports), `internal/collectors` (read-only collectors),
`examples/quickstart` (the lab), `scripts` (drill runners, e2e lab,
screenshot tools), `docs`.

## License

Apache License 2.0.
