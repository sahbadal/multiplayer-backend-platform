# Client and game server protocol

How a game client and a dedicated game server talk to this backend. Field names and event types below are exact.

| Service | Address (local) | Used by |
|---|---|---|
| identity | `http://localhost:8080` | game client (login, tokens) |
| social | `ws://localhost:8082/ws` | game client (presence, friends, parties, chat, matchmaking) |
| profile | `localhost:8081` (gRPC) | game client (profile, inventory) |
| matchmaker | `localhost:8083` (gRPC) | game server (`VerifyJoinTicket`, `EndMatch`) |
| persistence | `localhost:8084` (gRPC) | game server (`SubmitMatchResult`) |

## 1. Login (HTTP)

Every HTTP response uses the same envelope:

```json
{ "success": true, "message": "Logged in", "data": { } }
```

On failure `success` is `false` and `message` says what went wrong.

### Meta Quest

```http
POST /api/v1/auth/oauth/meta/quest
Content-Type: application/json

{ "user_id": "<Quest user id>", "nonce": "<nonce from the Quest platform SDK>" }
```

Response `data`:

```json
{ "access_token": "v4.local....", "refresh_token": "v4.local...." }
```

With `DEV_MODE=true` the nonce `mock_development_nonce` skips the Meta check, for local testing only.

### Other login methods

| Route | Body | Notes |
|---|---|---|
| `POST /api/v1/auth/register-init` | `firstName`, `lastName`, `email`, optional `dob` | emails a 6-digit code |
| `POST /api/v1/auth/register-verify` | `email`, `code` | returns tokens |
| `POST /api/v1/auth/login-challenge` | `email` | returns a WebAuthn (passkey) challenge |
| `POST /api/v1/auth/login-verify-passkey` | `email`, `credential` | returns tokens |
| `GET /api/v1/auth/oauth/google/login` | — | redirects to Google |
| `POST /api/v1/auth/refresh` | `refresh_token` | returns a new token pair |
| `POST /api/v1/auth/logout` | `refresh_token` | needs `Authorization: Bearer <access token>` |

Send the access token as `Authorization: Bearer <access_token>`. When it expires, call `/refresh`.

## 2. WebSocket (social)

### Connect

- **Native clients** (Unity, Unreal, Godot): send the header `Authorization: Bearer <access_token>`.
- **Browsers** cannot set headers. Pass two subprotocols instead: `mbp.v1` and `bearer.<access_token>`:

  ```js
  new WebSocket("ws://localhost:8082/ws", ["mbp.v1", "bearer." + accessToken]);
  ```

### Messages

Client to server:

```json
{ "type": "match.queue_join", "payload": { "mode": "casual", "region": "local" } }
```

Server to client (`ts` is Unix milliseconds):

```json
{ "type": "match.queued", "payload": { }, "ts": 1766400000000 }
```

Messages are JSON while `WS_JSON_MODE=true` (the default).

### Staying connected

- Send `{"type":"ping"}` every 30 seconds. The server answers `pong` and keeps your presence alive (it expires after `WS_PRESENCE_TTL`, 90 s by default).
- If the connection drops, reconnect within `WS_RECONNECT_GRACE` (30 s). You get `session.resumed` with your previous status and party, and you stay in your party and queue.

### Client to server events

| Type | Payload | What it does |
|---|---|---|
| `ping` | — | Keeps presence alive; answered with `pong` |
| `friend.request` | `{ "toUserId" }` | Sends a friend request |
| `friend.accept` | `{ "fromUserId" }` | Accepts a request |
| `friend.decline` | `{ "fromUserId" }` | Declines a request |
| `party.invite` | `{ "toUserId" }` | Invites a player; creates your party if you have none |
| `party.join` | `{ "partyId" }` | Joins a party you were invited to |
| `party.decline` | `{ "partyId" }` | Declines an invite |
| `party.leave` | `{ "partyId" }` | Leaves the party; the next member becomes leader |
| `party.disband` | `{ "partyId" }` | Leader only: ends the party |
| `chat.party` | `{ "message" }` | Message to your party |
| `chat.direct` | `{ "targetUserId", "message" }` | Private message |
| `match.queue_join` | `{ "mode", "region" }` | Joins the queue. In a party, only the leader can queue, and the whole party joins |
| `match.queue_leave` | `{ "mode", "region" }` | Leaves the queue (not possible once a match is found) |
| `notification.list` | `{ "unreadOnly", "limit", "offset" }` | Lists notifications |
| `notification.unread_count` | — | Counts unread notifications |
| `notification.mark_read` | `{ "notificationId" }` | Marks one as read |
| `notification.mark_all_read` | — | Marks all as read |

### Server to client events

| Type | Payload |
|---|---|
| `pong` | — |
| `error` | `{ "message" }` |
| `session.resumed` | `{ "userId", "connectionId", "status", "partyId" }` |
| `presence.status.updated` | `{ "userId", "status" }`: `online`, `away`, `busy`, `queueing` or `playing` |
| `friend.online` / `friend.offline` | `{ "userId" }` |
| `friend.request.received` | `{ "fromUserId" }` |
| `friend.accepted` | `{ "byUserId" }` |
| `party.invite.received` | `{ "partyId", "fromUserId" }` |
| `party.joined` | `{ "partyId", "members": [userId] }` |
| `party.declined` | `{ "partyId", "byUserId" }` |
| `party.member.left` | `{ "partyId", "userId" }` |
| `party.leader.changed` | `{ "partyId", "newLeaderId" }` |
| `party.disbanded` | `{ "partyId" }` |
| `party.state.updated` | `{ "partyId", "activityState" }`: `idle`, `searching` or `playing` |
| `chat.party.received` / `chat.direct.received` | `{ "senderId", "message", "ts" }` |
| `match.queued` | `{ "mode", "region", "alreadyQueued", "queueSize" }` |
| `match.queue_left` | `{ "mode", "region" }` |
| `match.found` | `{ "matchId", "serverAddr", "joinTicket", "players", "mode", "region" }` |
| `match.ended` | `{ "matchId", "mode", "region" }` |
| `notification.created` | a notification (below) |
| `notification.list.result` | `{ "items": [notification] }` |
| `notification.unread_count.result` | `{ "count" }` |
| `notification.marked_read` | a notification |
| `notification.all_marked_read` | `{ "updatedCount" }` |

A notification is `{ "id", "userId", "type", "title", "message", "data", "sourceId", "isRead", "createdAt", "readAt" }`.

### A match, from the client's side

1. Send `match.queue_join`. You get `match.queued` and your status becomes `queueing`.
2. When a match is ready you get `match.found`. Connect to `serverAddr` and send your `joinTicket` to the game server. Each player gets their own ticket; never share it.
3. When the game server ends the match you get `presence.status.updated` (`online`), then `match.ended`. Party members also get `party.state.updated` (`idle`).

## 3. Game server contract

The provisioner (Edgegap, or the local one in development) starts one game server per match and sets these environment variables:

| Variable | Meaning |
|---|---|
| `MATCH_ID` | The match this server runs |
| `MATCH_MODE`, `MATCH_REGION` | Queue the match came from |
| `EXPECTED_PLAYERS` | Comma-separated user IDs on the roster |
| `S2S_TOKEN` | This server's token; valid for this match only |

Send the token on every call as gRPC metadata: `authorization: Bearer <S2S_TOKEN>`.

### When a player connects: `matchmaker.MatchmakerService/VerifyJoinTicket`

```proto
VerifyJoinTicketRequest  { join_ticket }
VerifyJoinTicketResponse { user_id, match_id }
```

| Result | Meaning |
|---|---|
| OK | Let the player in as `user_id` |
| `Unauthenticated` | Ticket is invalid or expired (`JOIN_TICKET_TTL`, 5 min by default) |
| `PermissionDenied` | Ticket is for another match, or the player is not on the roster |
| `FailedPrecondition` | The match has already ended |

A player who reconnects can reuse the same ticket until it expires.

### When the match ends

1. `persistence.PersistenceService/SubmitMatchResult`:

   ```proto
   MatchResultRequest {
     match_id, mode, region,
     ended_at,                 // Unix seconds
     players: [ PlayerResult { user_id, xp_earned, coins_earned, quests_done,
                               distance_km, playtime_mins, last_location, winner,
                               loot: [ LootItem { item_id, item_type, metadata, quantity } ] } ]
   }
   ```

   The result must list exactly the players on the roster and stay within the reward caps (`MATCH_MAX_XP`, `MATCH_MAX_COINS`, `MATCH_MAX_QUESTS`, `MATCH_MAX_LOOT_QUANTITY`). Each match is accepted once; a retry after success returns `AlreadyExists`, which you can treat as success.

2. `matchmaker.MatchmakerService/EndMatch` with `{ match_id }`. Always call it, even if the result failed, so players are not left in `playing`. It is safe to call twice.

`cmd/dummy-game-server` follows this contract and is the shortest working example.

## 4. Profile (gRPC)

`profile.ProfileService`, with `authorization: Bearer <access_token>` metadata:

| RPC | Purpose |
|---|---|
| `GetInitState` | Everything a client needs after login: profile, progression, equipment |
| `GetMatchmakingStats` | MMR and match stats |
| `GetInventory` | Items the player owns |
| `EquipItem` / `UnequipItem` | Change equipment |
| `UseItem` | Consume an item |
| `UpdateUsername` / `UpdateAvatarData` | Edit the profile |

Request and response fields are in [`proto/profile.proto`](../proto/profile.proto).