# stembot-go

A Go port of [stembot-rust v3.1.0](https://github.com/phnomcobra/stembot-rust/releases/tag/v3.1.0), wire- and protocol-compatible with [stembot-rust](https://github.com/phnomcobra/stembot-rust) and [stembot-python](https://github.com/phnomcobra/stembot-python). Stembot is a distributed agent framework: each agent runs an encrypted HTTP server, exchanges messages and tickets with peers over a self-healing mesh (gateway routing, route advertisements, peer discovery), and executes remote commands, file transfers, and benchmarks on behalf of a control CLI.

See [SPEC.md](SPEC.md) for the porting requirements and [CHANGELOG.md](CHANGELOG.md) for release notes.

## Project layout

```
cmd/
  agt-server/      HTTP server: /control and /mpi endpoints, scheduled maintenance
  agt-configure/    seeds the kvstore configuration and provisions user keys
  agt-control/      CLI for peer management, remote execution, file transfer, benchmarking
internal/
  models/           wire-format data structures (JSON-compatible with Rust/Python)
  dao/               generic document-oriented SQLite store + query engine
  cryptoutil/        AES-256-EAX, PBKDF2 user-key derivation, local key manager
  nonce/             replay-attack protection
  collections/       shared collection singletons (messages, tickets, peers, routes, keys, kvstore)
  config/            agent configuration singleton (backed by the kvstore)
  executor/          file I/O, subprocess execution, encrypted HTTP agent client
  messaging/         message queueing, whitelist/size filtering, forwarding
  peering/           peer and route management, route advertisements
  ticketing/         ticket lifecycle and hop tracing
  processor/         HTTP handlers, control-form dispatch, message routing, background tasks
  cli/               agt-control subcommand implementations
school/              unrelated coursework, preserved as-is
scripts/             build/run scripts (agt-control.sh, run.sh, build-deb.sh, build-school.sh, run-school.sh)
etc/                 systemd unit file for packaged deployments
```

## Building

Requires Go 1.23+.

```sh
go build ./...
go test ./...
```

## Running an agent

```sh
go run ./cmd/agt-configure --port 8080 --client-local
go run ./cmd/agt-server
```

In another terminal, use `agt-control` to manage peers and run commands:

```sh
go run ./cmd/agt-control discover http://other-agent:8080/mpi
go run ./cmd/agt-control stat <agtuuid>
go run ./cmd/agt-control run <agtuuid> "uname -a"
go run ./cmd/agt-control put ./local-file.txt /remote/path.txt --dst-agtuuid <agtuuid>
go run ./cmd/agt-control bench <agtuuid>
```

Before any encrypted traffic can flow between two agents, they must share a key: provision a matching passphrase-derived user key on both sides (see the Docker Compose mesh below for an example), or wait for automatic key exchange once peers have discovered each other.

> **Discovery is one-directional.** `agt-control discover <url>` teaches the *local* agent the remote peer's URL, but not vice versa. For an agent to receive ticket responses or forwarded messages directly (rather than relying on polling), the remote agent must discover the local agent too — or the local agent must set `--polling` so it periodically pulls pending messages from the remote. The bundled Docker Compose mesh demonstrates both patterns.

## Docker Compose mesh

```sh
./scripts/run.sh
```

This builds the image and starts a 5-agent mesh (`g1`-`g5`) in a line topology (`g1 - g2 - g3 - g4 - g5`), provisioning a shared user key and running `agt-control discover`/`set-user-key` between neighbors. Use `scripts/agt-control.sh <service> <args...>` to run `agt-control` inside a running container, e.g.:

```sh
./scripts/agt-control.sh g1 stat g2
```

## Packaging

`scripts/build-deb.sh` builds a `.deb` package containing the three binaries and a systemd unit (`etc/agt-server.service`) that stores its SQLite databases under `/var/agt/` (set via `STEMBOT_DEBIAN=1`).

## Design notes

- SQLite access uses [`modernc.org/sqlite`](https://pkg.go.dev/modernc.org/sqlite) (pure Go, no CGO), unlike stembot-rust's CGO-bound `rusqlite`.
- AES-256-EAX is hand-implemented in `internal/cryptoutil` (CMAC/OMAC per NIST SP 800-38B plus CTR mode from the standard library), since no mature Go EAX package exists; it is cross-checked against a PyCryptodome-generated test vector in `internal/cryptoutil/eax_test.go`.
- Request/response JSON validation at HTTP boundaries uses [`github.com/grahms/godantic`](https://pkg.go.dev/github.com/grahms/godantic); wire-format serialization uses `encoding/json` with custom marshal/unmarshal methods on the tagged-union types (`ControlForm`, `NetworkMessage`) to replicate Rust's internally-tagged enums / Python's discriminated unions.
- Unlike stembot-rust, the local key-storage master key is always file-backed (no OS keyring integration), since this agent targets containerized/headless deployments.
