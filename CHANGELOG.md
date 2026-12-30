# Changelog

All notable changes to this project will be documented in this file.

## [3.1.0] - 2026-12-30

### Added
- Initial Go port of [stembot-rust v3.1.0](https://github.com/phnomcobra/stembot-rust/releases/tag/v3.1.0), wire- and protocol-compatible with stembot-rust and stembot-python.
- `agt-server`, `agt-configure`, and `agt-control` binaries under `cmd/`.
- Core agent engine under `internal/`: `models` (wire-format data structures), `dao` (generic document-oriented SQLite store with a small query-expression language), `crypto` (AES-256-EAX authenticated encryption, PBKDF2-HMAC-SHA256 user-key derivation, local key manager), `nonce` (replay-attack protection), `executor` (file transfer, subprocess execution, encrypted HTTP agent client), `messaging` (message queueing, whitelist/size filtering, forwarding), `peering` (peer and route management, route advertisements), `ticketing` (ticket lifecycle and tracing), `processor` (`/control` and `/mpi` HTTP handlers, control-form dispatch, network-message routing, scheduled background tasks), and `cli` (the `agt-control` subcommands: `discover`, `delete`, `stat`, `bench`, `put`, `run`, `set-user-key`, `test`).
- `docker-compose.yml` and `Dockerfile` reproducing stembot-rust's 5-agent (`r1`-`r5`) mesh demonstration, plus `scripts/agt-control.sh`, `scripts/run.sh`, and `scripts/build-deb.sh`.
- Unit tests ported from stembot-rust/stembot-python as data contracts, including a byte-exact cross-check of the AES-256-EAX implementation against a PyCryptodome-generated test vector and of PBKDF2 user-key derivation against the stembot-rust fixture.

### Fixed
- `dao.NewDocument` now sets a 5s SQLite `busy_timeout` on every connection, so file-backed databases (`kvstore.sqlite`, `keys.sqlite`, `peers.sqlite`, ...) opened concurrently by multiple processes (e.g. `agt-configure`/`agt-control` CLI invocations alongside the long-running `agt-server`) wait for a lock to clear instead of failing instantly with `SQLITE_BUSY`.
- `agt-server`'s `every` scheduler now skips (and logs a warning for) a non-positive interval instead of panicking with "non-positive interval for NewTicker", which could previously crash the server when a timeout config value was unset or failed to load.

### Notes
- SQLite access uses `modernc.org/sqlite` (pure Go, no CGO) rather than a C SQLite binding, simplifying cross-compilation and container builds.
- Request/response JSON validation at HTTP boundaries uses `github.com/grahms/godantic`; wire-format serialization uses `encoding/json` with custom `MarshalJSON`/`UnmarshalJSON` on the tagged-union types (`ControlForm`, `NetworkMessage`) to replicate Rust's internally-tagged enum / Python's discriminated union encoding.
- The local key-storage master key is always file-backed (`stembot-master.key`, owner-only permissions); unlike stembot-rust, no OS keyring integration is implemented, since this agent targets containerized/headless deployments where a keyring is rarely available. Key storage is implementation-local in all three implementations (see stembot-rust's 3.0.0 migration notes), so this does not affect wire compatibility.
- The `school/` folder and its build/run scripts are unrelated coursework preserved as-is from the original workspace.
