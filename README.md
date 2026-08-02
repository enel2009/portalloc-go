# portalloc-go

`portalloc-go` hands out free local ports from a fixed window and keeps the
reservations in a JSON file. It started as a helper for integration suites that
kept colliding on 8080; the lease model means a crashed run stops pinning a
port after its TTL instead of blocking everyone until someone cleans up.

## Behaviour

- Windows are inclusive: `--range 9000-9100` offers 101 candidate ports.
- The lowest free port always wins, so repeated runs are predictable.
- Each lease records an owner label and an RFC 3339 expiry timestamp.
- Expired leases are reaped on every load; nothing needs a cron job.
- State is written through a temp file plus rename, so a partial write cannot
  leave a truncated reservation file behind.
- Releasing a port outside the window, or one that is not leased, is an error
  rather than a silent no-op.

## Usage

```
go build -o portalloc .
./portalloc --range 9000-9010 --lease 90s --owner e2e allocate
./portalloc --range 9000-9010 list
./portalloc --range 9000-9010 --port 9000 release
```

`allocate` prints the bare port on stdout so callers can capture it:

```
PORT=$(./portalloc --range 9000-9010 --owner e2e allocate)
```

`list` prints the active leases as JSON, sorted by port. The state file defaults
to `portalloc.json` in the working directory and can be moved with `--state`.

## Known limits

- Reservations are advisory: nothing stops another process from binding the
  port, so treat this as collision avoidance rather than a lock.
- The allocator never probes the OS, so a port already in use can still be
  handed out.
- There is no daemon mode and no coordination between hosts.

## Tests

```
go test ./...
```
