# Multiplayer Backend Platform

[![CI](https://github.com/sahbadal/multiplayer-backend-platform/actions/workflows/cicd.yml/badge.svg)](https://github.com/sahbadal/multiplayer-backend-platform/actions/workflows/cicd.yml)
[![Go](https://img.shields.io/badge/Go-1.26-00ADD8?logo=go)](https://go.dev)
[![License](https://img.shields.io/badge/license-MIT-blue)](LICENSE)

A backend for multiplayer games, written in Go: player accounts, friends and parties, skill-based matchmaking, dedicated game server provisioning, and safe, asynchronous saving of match results.

![Two players getting matched, playing and coming back online](docs/demo.gif)

## What it does

- **Accounts:** email OTP sign-up, passkey (WebAuthn) login, Google OAuth and Meta Quest login. PASETO v4 access and refresh tokens, with rate limits on every auth route.
- **Social:** real-time WebSocket server for presence, friends, parties, party and direct chat, and durable notifications. Sessions resume after a reconnect.
- **Matchmaking:** per-mode, per-region queues. Solo players and whole parties (rated by their members' average MMR) are matched by skill, and the accepted skill gap widens the longer someone waits.
- **Game servers:** one dedicated server per match, through Edgegap or a local provisioner for development. Each player gets a personal join ticket; the server gets its own match-scoped token.
- **Results:** the game server submits the result, the backend checks it against the real match roster and reward caps, accepts it exactly once, and a worker writes it to Postgres through an SQS FIFO queue.
- **Profiles:** progression, MMR, inventory, equipment and reward history.

## Architecture

```mermaid
flowchart LR
    client([Game client])
    gs([Game server])

    client -- HTTPS --> identity
    client -- WebSocket --> social
    client -- gRPC --> profile

    social -- "gRPC (service token)" --> matchmaker
    social -- gRPC --> profile
    matchmaker -- "starts one per match" --> gs
    gs -- "result (S2S token)" --> persistence
    gs -- "EndMatch (S2S token)" --> matchmaker
    persistence -- SQS FIFO --> dbsync[db-sync worker]

    identity & profile & social & dbsync --> pg[(Postgres)]
    social & matchmaker & persistence & identity --> vk[(Valkey)]
```

| Service | Port | Role |
|---|---|---|
| `identity-server` | 8080 (HTTP) | Sign-up, login, tokens, account deletion |
| `profile-server` | 8081 (gRPC) | Profile, progression, inventory |
| `social-server` | 8082 (HTTP + WS) | Presence, friends, parties, chat, notifications, queue entry |
| `matchmaker-server` | 8083 (gRPC) | Queues, match selection, server provisioning |
| `persistence-server` | 8084 (gRPC) | Validates and accepts match results |
| `db-sync-worker` | — | Writes accepted results to Postgres |

### Life of a match

```mermaid
sequenceDiagram
    participant C as Players
    participant S as Social
    participant M as Matchmaker
    participant G as Game server
    participant P as Persistence
    participant W as db-sync

    C->>S: match.queue_join
    S->>M: JoinQueue (service token)
    M->>M: pick a fair match, claim the entries
    M->>G: start server (roster + S2S token)
    M-->>S: match.found (pub/sub)
    S-->>C: match.found + each player's own join ticket
    G->>P: SubmitMatchResult (S2S token)
    P->>P: roster check, reward caps, accept once
    P->>W: SQS FIFO
    W->>W: save result, update stats
    G->>M: EndMatch (S2S token)
    M-->>S: match.ended
    S-->>C: back online, party idle
```

## Quick start

You need Docker and Go 1.26 (Go is only needed for the smoke test).

```bash
git clone https://github.com/sahbadal/multiplayer-backend-platform.git
cd multiplayer-backend-platform
cp .env.example .env
```

Generate four keys and paste them into `.env` as `ACCESS_PASETO_KEY`, `REFRESH_PASETO_KEY`, `S2S_PASETO_KEY` and `SERVICE_PASETO_KEY`:

```bash
for i in 1 2 3 4; do openssl rand -hex 32; done
```

Start everything (Postgres, Valkey, a local SQS and all six services):

```bash
docker compose --profile app up -d --build
```

Then:

- open **http://localhost:8082/demo** and press **Play a match**, or
- run the end-to-end test: `go run ./cmd/smoke-test -game-server`

With [Task](https://taskfile.dev) installed, `task stack`, `task smoke` and `task down` do the same.

## Design notes

- **Async result writes.** The game server only waits for validation, not for the database. Results go through an SQS FIFO queue keyed by match ID, and the worker is idempotent, so a retried message is never applied twice.
- **Three kinds of tokens.** Players use access tokens. Internal services prove who they are with short-lived service tokens. Each game server gets an S2S token that is valid for its own match only, so a leaked token cannot end or score another match.
- **Results are checked, not trusted.** Persistence rejects results for unknown matches, players who were not in the match and rewards above the configured caps, and accepts each match once.
- **Fair queues.** Every waiting entry is tried as the anchor, longest wait first, so one outlier cannot block the queue. Entries are claimed with individual `ZREM`s, so two matchmaker instances never put the same player in two matches.
- **Elo ratings.** After each match, winners gain and losers lose the same amount, based on the two teams' average MMR: beating a stronger team is worth far more than beating a weaker one.
- **Clean match end.** `EndMatch` publishes `match.ended`; social servers move players back to online and parties back to idle. If a game server crashes and never calls `EndMatch`, a reaper ends the match after `MATCH_MAX_DURATION`.
- **Browser-friendly WebSockets.** Browsers pass the access token as a WebSocket subprotocol instead of in the URL, so it never lands in access logs.

## Project layout

```
cmd/            one main package per service, plus the smoke test and the dummy game server
internal/       service code: identity, profile, social, matchmaker, persistence, dbsync
pkg/            shared code: middleware (auth, rate limits, tokens), cache, database, logging
proto/, pb/     gRPC definitions and generated code
deploy/         local SQS config
init.sql        database schema
```

## Testing

```bash
go test -race -p 1 ./...            # unit and integration tests (needs Postgres and Valkey)
go run ./cmd/smoke-test             # end-to-end against running services
go run ./cmd/smoke-test -game-server
```

CI runs build, vet, gofmt, the full test suite against real Postgres and Valkey, and builds every Docker image.

## Client and game server API

[`docs/protocol.md`](docs/protocol.md) lists every login route, WebSocket event and game server call, with exact payloads. For Unity, [`examples/unity`](examples/unity) has a ready-made client: copy two scripts, press Play and join the queue.

## Configuration

Every setting is an environment variable; [`.env.example`](.env.example) lists them all with local defaults. `DEV_MODE=true` turns on the mock Meta Quest login and the demo page, and must stay off in production.

## Limitations and next steps

- The dummy game server simulates a match; it does not accept player connections. A real game server checks each connecting player with the `VerifyJoinTicket` RPC and runs the game.
- With Photon (or another relay), use this backend for accounts, social and matchmaking and the match ID as the room name; saving results needs a trusted server, such as Photon Fusion in server mode.
- The Edgegap provisioner is implemented and unit-tested, but not yet run against a live Edgegap app.
- Server provisioning runs inside the match loop, so a slow provider delays other matches in the same queue.
- Not yet built: leaderboards and seasons, an in-game shop, metrics and tracing, Kubernetes manifests.

## License

[MIT](LICENSE)