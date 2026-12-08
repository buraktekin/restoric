# Hands-on walkthrough: from an empty machine to a READY backup

In about 15 minutes you will:

1. start a real PostgreSQL server (any major from 14 to 19) with WAL archiving,
2. fill it with a small online-shop database,
3. back it up with [pgBackRest](https://pgbackrest.org) (the most common
   physical backup tool for PostgreSQL),
4. ask Restoric whether that backup can be restored,
5. prove it with a restore drill and reach **READY 99.5%**,
6. break the backups on purpose and watch Restoric catch every problem,
7. do the same for `pg_dump` files and storage snapshots.

Everything runs inside one disposable Docker container. Nothing touches your
machine or any real database.

> **Short on time?** Inside the container, `lab.sh all` runs every step below
> in order and prints each command before running it.

---

## 0. Get the lab

You need [Docker](https://docs.docker.com/get-docker/) and a copy of this
repository.

```sh
git clone https://github.com/buraktekin/restoric.git
cd restoric
docker build -t restoric-lab -f examples/quickstart/Dockerfile .
docker run --rm -it --hostname restoric-lab restoric-lab
```

The image uses PostgreSQL 18 by default. To match your production version,
add `--build-arg PG_MAJOR=14` (any of 14 to 19) to `docker build`. Every
step below is tested on each of them in CI. The screenshots were taken on
PostgreSQL 16, so version numbers in them may differ from yours.

You are now in a shell as the `postgres` user, in `/lab`:

```
postgres@restoric-lab:/lab$
```

What the image contains:

| Path | What it is |
| --- | --- |
| `/usr/local/bin/restoric` | the Restoric CLI, built from this repository |
| `/usr/local/bin/drill-*.sh` | reference restore-drill runners from `scripts/` |
| `/etc/pgbackrest/pgbackrest.conf` | pgBackRest config: repository in `/lab/repo`, keep 2 full backups |
| `/lab/quickstart/` | sample data, checks and snapshot examples from `examples/quickstart/` |

Leaving the container (`exit`) deletes everything. Run `docker run` again to
start fresh.

---

## 1. Start PostgreSQL with WAL archiving

A base backup is a copy of the data files. To restore it to a consistent
state, or to any later moment, PostgreSQL also needs the **WAL** (write-ahead
log): the stream of every change. `archive_command` hands each finished WAL
file to pgBackRest so it lands next to the backups.

```sh
initdb -D /lab/pgdata --data-checksums >/dev/null
cat >> /lab/pgdata/postgresql.conf <<'CONF'
listen_addresses = ''
unix_socket_directories = '/tmp'
wal_level = replica
archive_mode = on
archive_command = 'pgbackrest --stanza=shop archive-push %p'
CONF
pg_ctl -D /lab/pgdata -l /lab/postgres.log -w start
```

## 2. Create the pgBackRest stanza

A *stanza* is pgBackRest's name for "one database cluster and its backups".
`check` forces a WAL switch and confirms the file arrived in the archive.

```sh
pgbackrest --stanza=shop stanza-create
pgbackrest --stanza=shop check
```

No output means success.

## 3. Load the sample shop database

[`seed.sql`](../examples/quickstart/seed.sql) creates customers, products,
orders and order items, plus a `shop_owner` role that owns the tables. That
role matters later: a restore fails if roles are missing.

```sh
createdb shop
psql -q -d shop -f /lab/quickstart/seed.sql
psql -d shop -c 'select (select count(*) from customers) customers, (select count(*) from orders) orders, (select count(*) from order_items) items'
```

```
 customers | orders | items
-----------+--------+-------
      1000 |  20000 | 59700
```

## 4. Take a full backup

```sh
pgbackrest --stanza=shop --type=full backup
pgbackrest --stanza=shop info
```

```
stanza: shop
    status: ok
    cipher: none

    db (current)
        wal archive min/max (16): 000000010000000000000001/000000010000000000000004

        full backup: 20261208-210947F
            timestamp start/stop: 2026-12-08 21:09:47+01 / 2026-12-08 21:09:49+01
            wal start/stop: 000000010000000000000004 / 000000010000000000000004
            database size: 37.2MB, database backup size: 37.2MB
            repo1: backup set size: 5.2MB, backup size: 5.2MB
```

Your labels and times will differ. Note the **wal start/stop** line: those
WAL files are required to make this backup consistent.

## 5. Keep writing after the backup

Real databases don't stop at backup time. Add 500 orders, then close the
current WAL file three times so the new changes get archived:

```sh
psql -q -d shop -f /lab/quickstart/new-orders.sql
for i in 1 2 3; do psql -q -d shop -c "update products set price_cents = price_cents + 1 where id <= 50"; psql -qAt -c 'select pg_switch_wal()' >/dev/null; done
ls /lab/repo/archive/shop/*/0000000100000000 | cut -c1-24 | uniq
```

```
000000010000000000000001
...
000000010000000000000007
```

A restore of the full backup can now replay segments 5 to 7 to get those 500
orders back. That only works if **every** segment is there.

## 6. Ask Restoric

```sh
restoric assess pgbackrest --repo /lab/repo --stanza shop --config /etc/pgbackrest/pgbackrest.conf
```

![First assessment: NOT_READY at 90%](assets/assess-first.svg)

How to read it:

- **The top line** is the verdict. `NOT_READY` at **90%**: the gate is 99%.
- **Each `PASS` / `FAIL` / `??` line** leads with what Restoric found. The
  dimmed line below says which failure it guards against.
- **Levels L1 to L3 are all green.** Restoric read `backup.info` and the
  manifest, checked that WAL is continuous from the backup to the newest
  segment, verified the checksum of all ~1,300 backed-up files and every
  archived WAL segment, and found PostgreSQL binaries of the same major for
  a restore.
- **L4 and L5 are `??`, not `PASS`.** Nobody has restored this backup yet.
  Metadata can't prove a restore works (broken pages, missing extensions and
  permission problems only show up when you try), so Restoric stops at 90%.
- **next steps** tells you exactly what raises the score.

`restoric` exits with code `1` (NOT_READY). Scripts and CI can act on that.

## 7. Run a restore drill

Restoric itself never restores anything; it's read-only by design. A
*drill runner* does the restore in a sandbox and writes a signed record of
what happened. [`drill-pgbackrest.sh`](../scripts/drill-pgbackrest.sh):

1. restores the latest backup into a temporary directory, on another port,
   with archiving **off** (it can never write into your real repository),
2. waits until PostgreSQL has replayed all WAL and accepts connections,
3. runs `amcheck` on every B-tree index (with `heapallindexed`), reads every
   row of every database with `pg_dumpall`, and runs your own checks from
   [`checks.sql`](../examples/quickstart/checks.sql),
4. signs the result with a secret key (HMAC-SHA256), so the record can't be
   edited afterwards.

```sh
head -c 32 /dev/urandom | base64 > /lab/drill.key && chmod 600 /lab/drill.key
export RESTORIC_DRILL_KEY=$(cat /lab/drill.key)
CHECKS_SQL=/lab/quickstart/checks.sql CHECKS_DB=shop drill-pgbackrest.sh shop > /lab/drill.json
restoric drill verify --in /lab/drill.json
grep -E '"(reached_consistency|check|detail)"' /lab/drill.json
```

![Restore drill output](assets/drill.svg)

Look at `custom_2`: the restored database has **20,500** orders. The backup
was taken at 20,000; the other 500 came back from the archived WAL. The drill
proved point-in-time recovery, not just the backup files.

> In production, keep the drill key in your secret store and only give it to
> the machine that runs drills. Anyone with the key can vouch for a restore.

## 8. Assess again, with the evidence

```sh
restoric assess pgbackrest --repo /lab/repo --stanza shop --config /etc/pgbackrest/pgbackrest.conf --drill /lab/drill.json
```

![READY at 99.5% with a signed drill](assets/assess-ready.svg)

**READY, 99.5%, exit code 0.** Restoric accepts a drill only if:

- the signature is valid (the record wasn't edited),
- it restored **this exact backup** (the record carries a hash of its manifest),
- it's fresh (default: under 7 days old),
- `amcheck` and the full read passed, plus every custom check you supplied.

## 9. Break it on purpose

Restoric is only useful if it catches problems that a green "backup succeeded"
message hides. Each experiment works on a **copy** of the repository.

### 9a. One archived WAL file goes missing

This happens in real life: a lifecycle rule on a bucket, a full disk during
`archive-push`, someone cleaning up "old logs".

```sh
rm -rf /lab/repo-gap && cp -a /lab/repo /lab/repo-gap
SEG=$(ls /lab/repo-gap/archive/shop/*/0000000100000000 | grep -v backup | sort | tail -2 | head -1)
rm /lab/repo-gap/archive/shop/*/0000000100000000/$SEG
restoric assess pgbackrest --repo /lab/repo-gap --stanza shop --config /etc/pgbackrest/pgbackrest.conf --drill /lab/drill.json
```

![A single missing WAL segment drops the verdict to 50%](assets/wal-gap.svg)

`pgbackrest info` would still say `status: ok`. Restoric reports **P04 WAL
gap** and drops to **50%**, even though a valid drill is attached. A drill
can never outrank a structural failure: everything after the gap is
unrecoverable.

### 9b. A single byte rots inside a backed-up file

```sh
rm -rf /lab/repo-rot && cp -a /lab/repo /lab/repo-rot
F=$(find /lab/repo-rot/backup/shop -path '*F/pg_data/base/*' -name '*.gz' -size +8k | sort | head -1)
printf X | dd of="$F" bs=1 seek=100 conv=notrunc 2>/dev/null
restoric assess pgbackrest --repo /lab/repo-rot --stanza shop --config /etc/pgbackrest/pgbackrest.conf --drill /lab/drill.json
```

Restoric re-hashes every file against the manifest: **P02** fails, naming the
damaged file, and the verdict drops to **80%**.

![Breakage scenarios at a glance](assets/breakage.svg)

The screenshot above shows this and every scenario from steps 10 and 11,
filtered to the verdict and the failing rule.

## 10. Logical backups (`pg_dump`)

The same idea works for dumps. The usual traps: the dump is truncated (disk
full, killed job), or it restores fine **except** that the roles it references
don't exist on the new server.

```sh
pg_dump -Fc -d shop -f /lab/shop.dump
pg_dumpall --globals-only -f /lab/globals.sql
cd /lab && sha256sum shop.dump > shop.dump.sha256
restoric assess dump --file /lab/shop.dump
```

Without the globals file, Restoric stops at **50%** (rule **L02**): the dump
does `ALTER TABLE ... OWNER TO shop_owner`, and that role won't exist on a
fresh server. A restore would fail halfway. Pass the globals and drill it:

```sh
CHECKS_SQL=/lab/quickstart/checks.sql drill-pgdump.sh /lab/shop.dump /lab/globals.sql > /lab/dump-drill.json
restoric assess dump --file /lab/shop.dump --globals /lab/globals.sql --drill /lab/dump-drill.json
```

**READY 99.5%.** `drill-pgdump.sh` restores the globals and the dump into a
throwaway cluster with stop-on-error, then runs the same validations.

Now a truncated dump:

```sh
head -c 300000 /lab/shop.dump > /lab/truncated.dump
restoric assess dump --file /lab/truncated.dump --globals /lab/globals.sql
```

**L05** fails: `pg_restore` reads the archive's table of contents fine, but
hits end-of-file while reading the data. Restoric reads all of it, so
truncation can't hide.

Restoric also picks up the `shop.dump.sha256` sidecar automatically (rule
**L06**). If the file changes after it was written, the checksum mismatch is
reported.

## 11. Storage snapshots

Disk snapshots (EBS, Azure Disk, Kubernetes `VolumeSnapshot`) are fast, but
two mistakes make them silently unrestorable:

- **snapshotting only the data volume** when `pg_wal` or tablespaces live on
  other volumes;
- **snapshotting volumes at different moments** without a consistency group.

Restoric reads a small manifest describing the snapshot set (see
[`snapshots/`](../examples/quickstart/snapshots)):

```sh
restoric assess snapshot --manifest /lab/quickstart/snapshots/good.json        # 90%: consistent, needs a drill
restoric assess snapshot --manifest /lab/quickstart/snapshots/split.json       # S02: volumes 4.25 s apart
restoric assess snapshot --manifest /lab/quickstart/snapshots/missing-wal.json # S01: no WAL volume
```

For CloudNativePG on Kubernetes, skip the manifest and pass
`kubectl get volumesnapshot -o json` output directly; see
[usage](usage.md#commands).

## 12. JSON and exit codes for scripts and CI

```sh
restoric assess pgbackrest --repo /lab/repo --stanza shop --config /etc/pgbackrest/pgbackrest.conf --drill /lab/drill.json --format json > /lab/report.json; echo "exit code: $?"
grep -E '"(verdict|confidence|assurance_level)"' /lab/report.json
```

```
exit code: 0
  "assurance_level": 5,
  "confidence": 0.995,
  "verdict": "READY",
```

| Exit code | Meaning |
| --- | --- |
| `0` | READY |
| `1` | NOT_READY (read the report) |
| `2` | Restoric couldn't run (bad flags, unreadable repository) |

Add `--save-evidence bundle.json` to keep everything Restoric looked at.
`restoric replay --evidence bundle.json` re-runs the assessment later and
produces byte-identical output, which is useful for audits.

---

## Using it on your real backups

Restoric is read-only. Run it on a host that can **read** your pgBackRest
repository (a POSIX path in v0.0.1) and ideally has the same PostgreSQL
version you would restore with:

```sh
restoric assess pgbackrest --repo /var/lib/pgbackrest --stanza main --config /etc/pgbackrest/pgbackrest.conf
```

Then schedule a drill (weekly is a good start) on a separate machine and pass
its record to the nightly assessment. See the README for a cron and GitHub
Actions example, and [limitations](limitations.md) for what v0.0.1 can't see
yet.

## Without Docker (Ubuntu / Debian)

The lab is plain Ubuntu 24.04. On a throwaway Linux VM you can reproduce it
natively (this is also how CI tests it):

```sh
sudo apt-get install -y postgresql-16 pgbackrest   # plus Go 1.25+ from https://go.dev/dl
# Other majors: add apt.postgresql.org first, see examples/quickstart/Dockerfile
sudo systemctl stop postgresql
make build
sudo install -m 755 bin/restoric scripts/drill-*.sh examples/quickstart/lab.sh /usr/local/bin/
sudo mkdir -p /lab/repo /lab/log /lab/lock /etc/pgbackrest
sudo cp -r examples/quickstart /lab/quickstart
sudo cp examples/quickstart/pgbackrest.conf /etc/pgbackrest/pgbackrest.conf
sudo chown -R postgres:postgres /lab /etc/pgbackrest
sudo -iu postgres env PATH=/usr/lib/postgresql/16/bin:$PATH PGHOST=/tmp REPO_PATH=/lab/repo LAB=/lab bash
```

Then continue from step 1. On macOS, use the Docker lab.
