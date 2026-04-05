# Signalling v2 — API Reference

> Pure WebRTC signalling server with co-hosted STUN/TURN and SFU integration.

---

## Base URLs

| Protocol | URL |
|----------|-----|
| HTTP/REST | `https://<host>:8080` |
| WebSocket | `wss://<host>:8080` |
| SFU (internal) | `http://localhost:8081` *(signaling → SFU only, not client-facing)* |

---

## REST Endpoints

### Room Management

#### `POST /createroom`
Creates a new room. The caller becomes the **host**.

**Request**
```json
{ "name": "Alice" }
```

**Response `200`**
```json
{ "roomId": "a1b2c3d4", "clientId": "e5f6g7h8" }
```

---

#### `POST /joinroom/{roomId}`
Joins an existing room as a new participant.

**Request**
```json
{ "name": "Bob" }
```

**Response `200`**
```json
{ "roomId": "a1b2c3d4", "clientId": "x1y2z3w4" }
```

---

#### `DELETE /leaveroom/{roomId}/{clientId}`
Removes a client from the room.  
- If the leaving client is the **host**, host is automatically transferred to the next oldest client and all remaining clients receive a `hostChanged` WS push.  
- If the **last** client leaves, the room is deleted.

**Response `200`**
```json
{ "status": "ok" }
```

---

#### `GET /viewroom/{roomId}`
Returns the current room state and all active clients.

**Response `200`**
```json
{
  "roomId": "a1b2c3d4",
  "hostId": "e5f6g7h8",
  "clients": [
    { "clientId": "e5f6g7h8", "name": "Alice" },
    { "clientId": "x1y2z3w4", "name": "Bob" }
  ]
}
```

---

### TURN Credentials

#### `GET /room/{roomId}/{clientId}/turn-credentials`
Returns time-limited TURN credentials for the client.  
Requires `TURN_SECRET` and `TURN_PUBLIC_IP` to be set on the server.  
Client must be a member of the room.

**Response `200`**
```json
{
  "username":   "1735000000:e5f6g7h8",
  "credential": "base64hmac==",
  "urls":       ["turn:147.93.97.136:3479"],
  "ttl":        3600
}
```

**Error `503`** — `TURN_SECRET` not configured  
**Error `403`** — client not in room

---

### Permissions (RBAC)

#### `GET /room/{roomId}/{clientId}/permissions`
Returns the client's current media permissions.

**Response `200`**
```json
{
  "roomId":        "a1b2c3d4",
  "clientId":      "x1y2z3w4",
  "canAudio":      true,
  "canVideo":      true,
  "canScreenShare": true
}
```

---

#### `PUT /room/{roomId}/{clientId}/permissions?by={hostId}`
Host-only. Updates another client's permissions.  
All fields are **optional** — only supplied fields are changed.  
After update, the target client immediately receives a `permissionsUpdated` WS push.

**Request** *(partial update — send only what you want to change)*
```json
{ "canAudio": false }
```

**Response `200`**
```json
{
  "roomId":        "a1b2c3d4",
  "clientId":      "x1y2z3w4",
  "canAudio":      false,
  "canVideo":      true,
  "canScreenShare": true
}
```

**Error `403`** — `by` param is not the current host

---

### Screen Share

#### `POST /room/{roomId}/{clientId}/screen-share/start`
Sets this client as the active screen sharer.  
Only one client per room can share at a time. If someone else was already sharing, they receive a `stopScreenShare` WS push.

**Response `200`**
```json
{ "status": "ok", "previousSharer": "x1y2z3w4" }
```

---

#### `POST /room/{roomId}/{clientId}/screen-share/stop`
Stops the screen share. Only works if the caller is the current sharer (idempotent otherwise).

**Response `200`**
```json
{ "status": "ok" }
```

---

### Health

#### `GET /health`
```
200 OK
```

---

## WebSocket

### Connect
```
WS /ws/{roomId}/{clientId}
```
Connect **after** calling `createroom` or `joinroom`. The connection is identified by `roomId` + `clientId` from the URL.

---

### Message Format

All messages — in both directions — use this envelope:

```json
{
  "type":    "string",
  "from":    "clientId",
  "to":      "clientId",
  "payload": {}
}
```

> `from` is **always overwritten server-side** from the authenticated connection identity — it cannot be spoofed by the client.

---

### Client → Client (P2P signaling, relayed through hub)

The hub validates that `to` is in the same room, then forwards the raw message. The server never inspects the payload.

| `type` | `payload` | Purpose |
|--------|-----------|---------|
| `"sdp"` | `{ "type": "offer"\|"answer", "sdp": "..." }` | SDP offer or answer |
| `"ice"` | `{ "candidate": "...", "sdpMid": "...", "sdpMLineIndex": 0 }` | ICE candidate |
| `"signal"` | any | General-purpose signaling envelope |

**Example — send SDP offer to peer:**
```json
{
  "type": "sdp",
  "from": "e5f6g7h8",
  "to":   "x1y2z3w4",
  "payload": {
    "type": "offer",
    "sdp":  "v=0\r\no=- ..."
  }
}
```

---

### Server → Client (server-initiated pushes)

These are sent by the server as `from: "server"`. The client cannot trigger or spoof these.

| `payload.action` | Sent to | `payload` | Trigger |
|-----------------|---------|-----------|---------|
| `"hostChanged"` | All remaining clients | `{ "action": "hostChanged", "newHostId": "..." }` | Host left the room |
| `"stopScreenShare"` | The displaced sharer | `{ "action": "stopScreenShare" }` | Another client started screen sharing |
| `"permissionsUpdated"` | The target client | `{ "action": "permissionsUpdated", "canAudio": bool, "canVideo": bool, "canScreenShare": bool }` | Host updated the client's permissions |

**Example — permissions updated push:**
```json
{
  "type": "signal",
  "from": "server",
  "to":   "x1y2z3w4",
  "payload": {
    "action":   "permissionsUpdated",
    "canAudio": false,
    "canVideo": true,
    "canScreenShare": true
  }
}
```

---

## SFU Integration

The signaling server proxies SFU operations for clients over the existing WebSocket connection. Clients never talk to the SFU directly — all SFU HTTP calls are made server-side.

Enable by setting `SFU_URL` (default `http://localhost:8081`). When unset, all SFU message types are ignored and pure P2P relay continues to work unchanged.

---

### Client → SFU (via WebSocket)

Send these message types on the existing `/ws/{roomId}/{clientId}` connection. The `to` field is **not required** for SFU messages (the server uses the connection's own `roomId`/`clientId`).

#### `sfu-join`

Registers the client with the SFU for this room. Must be sent before any offer/ICE.

```json
{
  "type": "sfu-join",
  "from": "x1y2z3w4",
  "payload": {}
}
```

- Server calls `POST http://localhost:8081/room/{roomId}/{clientId}/sfu/join`
- On success (`201`): no reply sent to client
- On success: server also checks every **other** client already in the room for a pending SFU offer and pushes it to them (see [Renegotiation](#renegotiation))
- On failure: server sends `type: "sfu-error"` back to client

---

#### `sfu-offer`

Client sends its SDP offer to the SFU (publisher side).

```json
{
  "type": "sfu-offer",
  "from": "x1y2z3w4",
  "payload": { "type": "offer", "sdp": "v=0\r\n..." }
}
```

- Server calls `POST http://localhost:8081/room/{roomId}/{clientId}/sfu/offer` with body `{ "sdp": <payload> }`
- On success (`200`): server sends `sfu-answer` back to the **same** client:

```json
{
  "type": "sfu-answer",
  "from": "server",
  "to":   "x1y2z3w4",
  "payload": { "type": "answer", "sdp": "v=0\r\n..." }
}
```

- On failure: server sends `sfu-error`, does **not** emit `sfu-answer`

---

#### `sfu-answer`

Client sends its SDP answer to the SFU (subscriber renegotiation).

```json
{
  "type": "sfu-answer",
  "from": "x1y2z3w4",
  "payload": { "type": "answer", "sdp": "v=0\r\n..." }
}
```

- Server calls `POST http://localhost:8081/room/{roomId}/{clientId}/sfu/answer` with body `{ "sdp": <payload> }`
- Response is `204` — no reply sent to client

---

#### `sfu-ice`

Client sends an ICE candidate for the SFU peer connection.

```json
{
  "type": "sfu-ice",
  "from": "x1y2z3w4",
  "payload": {
    "candidate":     "candidate:...",
    "sdpMid":        "0",
    "sdpMLineIndex": 0
  }
}
```

- Server calls `POST http://localhost:8081/room/{roomId}/{clientId}/sfu/ice` with body `{ "candidate": <payload> }`
- Response is `204` — no reply sent to client

---

### Server → Client (SFU-initiated pushes)

These are sent by the server as `from: "server"` and are triggered by SFU events, not directly by the receiving client.

#### `sfu-answer`

Sent in response to a `sfu-offer` from the client (see above).

#### `sfu-offer` *(renegotiation)*

Sent to an **existing** subscriber when a new publisher joins the room, so they can renegotiate and receive the new tracks.

```json
{
  "type": "sfu-offer",
  "from": "server",
  "to":   "x1y2z3w4",
  "payload": { "type": "offer", "sdp": "v=0\r\n..." }
}
```

The client must respond with `sfu-answer` after setting the remote description.

#### `sfu-error`

Sent when any SFU HTTP call fails (4xx/5xx). The client's `roomId`/`clientId` are never substituted from client-supplied values — only the authenticated WS identity is used.

```json
{
  "type": "sfu-error",
  "from": "server",
  "to":   "x1y2z3w4",
  "payload": {
    "originalType": "sfu-offer",
    "error":        "sfu returned 500: ..."
  }
}
```

---

### Renegotiation

When a new publisher calls `sfu-join`, the SFU creates a new offer for every existing subscriber and stores it as a *pending offer*. The signaling server delivers these immediately after join by:

1. Calling `GET /room/{roomId}/{clientId}/sfu/pending-offer` for each other client in the room
2. If the SFU returns `200` (has a pending offer), sending it to that client as `type: "sfu-offer"` over WS
3. The subscriber receives the offer, renegotiates, and sends back `type: "sfu-answer"`

This is event-driven (no polling). The `204` response from `pending-offer` means no action is needed for that client.

---

### Disconnect / Leave

When a client's WebSocket closes (cleanly or unexpectedly), the server automatically calls:

```
DELETE http://localhost:8081/room/{roomId}/{clientId}/sfu/leave
```

This is idempotent — a `404` from the SFU is silently ignored. Clients do not need to send any explicit leave message.

---

### SFU Call Flow

```
Client A (publisher)          Signaling Server              SFU
       |                             |                        |
       |-- WS: sfu-join ------------>|                        |
       |                             |-- POST .../sfu/join -->|
       |                             |<-- 201 ---------------|
       |                             |                        |
       |                    [for each other client in room]   |
       |                             |-- GET .../sfu/pending-offer -->|
       |                             |<-- 204 (none yet) ------------|
       |                             |                        |
       |-- WS: sfu-offer ----------->|                        |
       |    payload: { sdp: offer }  |-- POST .../sfu/offer ->|
       |                             |<-- 200 { sdp: answer } |
       |<-- WS: sfu-answer ----------|                        |
       |                             |                        |
       |-- WS: sfu-ice candidates -->|-- POST .../sfu/ice --->|
       |                             |<-- 204 ---------------|
       |                             |                        |
       |========= media flows A → SFU ====================== |


Client B (subscriber joins after A)
       |                             |                        |
       |-- WS: sfu-join ------------>|                        |
       |                             |-- POST .../sfu/join -->|
       |                             |<-- 201 ---------------|
       |                             |                        |
       |                    [check Client A for pending offer] |
       |                             |-- GET .../sfu/pending-offer (A) -->|
       |                             |<-- 200 { sdp: offer } ------------|
       |<-- WS: sfu-offer (from server, to B) --------------- |
       |                             |                        |
       |-- WS: sfu-answer ---------->|                        |
       |                             |-- POST .../sfu/answer ->|
       |                             |<-- 204 ---------------|
       |                             |                        |
       |-- WS: sfu-ice candidates -->|-- POST .../sfu/ice --->|
       |                             |                        |
       |========= media flows SFU → B ====================== |
```

---

## Typical P2P Call Flow

```
Alice                        Server                        Bob
  |                            |                            |
  |-- POST /createroom ------->|                            |
  |<-- { roomId, clientId } ---|                            |
  |                            |                            |
  |                            |<-- POST /joinroom/roomId --| 
  |                            |--- { roomId, clientId } -->|
  |                            |                            |
  |-- WS /ws/roomId/aliceId -->|                            |
  |                            |<-- WS /ws/roomId/bobId ----|
  |                            |                            |
  |-- { type:"sdp",            |                            |
  |    to:"bobId",             |                            |
  |    payload:{offer} } ----->|--- forward to Bob -------->|
  |                            |                            |
  |                            |  { type:"sdp",             |
  |                            |    to:"aliceId",           |
  |                            |    payload:{answer} }      |
  |<----- forward to Alice ----|<---------------------------|
  |                            |                            |
  |-- { type:"ice", to:"bobId" } -->-- forward to Bob ----->|
  |<---- { type:"ice", to:"aliceId" } <-- forward to Alice--|
  |                            |                            |
  |========= P2P media via STUN/TURN relay ================|
```

---

## Current Status

| Feature | Status |
|---------|--------|
| Room / client lifecycle | Done |
| Permissions (RBAC) | Done |
| Screen share (single sharer) | Done |
| STUN server (NAT discovery) | Done |
| TURN server (relay for symmetric NAT) | Done |
| TURN time-limited credentials | Done |
| P2P WebSocket signaling relay | Done |
| SFU message routing (`sfu-join/offer/answer/ice`) | Done |
| SFU renegotiation push (`pending-offer` on join) | Done |
| SFU leave on WS disconnect | Done |
| `sfu-subscribe` / `sfu-unsubscribe` | Done *(SFU stub — media forwarding pending in SFU)* |

---

## Environment Variables

| Variable | Default | Description |
|----------|---------|-------------|
| `PORT` | `8080` | HTTP server port |
| `DATABASE_URL` | — | PostgreSQL connection string (required) |
| `STUN_PORT` | `3478` | UDP port for STUN server |
| `TURN_PORT` | `3479` | UDP port for TURN server |
| `TURN_PUBLIC_IP` | — | Public IP of the server (required for TURN) |
| `TURN_USERS` | `turnuser=turnpass` | Static TURN credentials (`user=pass,user2=pass2`) |
| `TURN_REALM` | `pion.ly` | TURN realm |
| `TURN_SECRET` | — | If set, enables time-limited TURN credentials via HMAC |
| `TURN_MIN_PORT` | `60000` | Min UDP port for TURN relay allocations |
| `TURN_MAX_PORT` | `60100` | Max UDP port for TURN relay allocations |
| `SFU_URL` | `http://localhost:8081` | Base URL of the SFU server. Leave empty to disable SFU integration |
