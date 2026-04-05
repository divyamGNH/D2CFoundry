# Signaling Service

## API Endpoints

### WS /ws/{roomId}/{clientId}
WebSocket endpoint used for real-time signaling (offers/answers/ICE, presence, etc.) between clients in a room.

**URL Parameters:**
- `{roomId}` - Required. The room ID.
- `{clientId}` - Required. The client ID connecting to the room.

**Example connection (JavaScript):**
```js
const ws = new WebSocket(`wss://your-server/ws/${roomId}/${clientId}`);
ws.onmessage = (event) => {
  const msg = JSON.parse(event.data);
  // handle signaling / presence messages
};
```

---

### POST /createroom
Creates a new room and generates a host client.

**Request:**
```bash
POST /createroom
Content-Type: application/json

{
  "name": "Host Name"  // Optional
}
```

**Response:**
```json
{
  "roomId": "abc12345",
  "clientId": "xyz67890"
}
```

---

### POST /joinroom/{roomId}
Joins an existing room and generates a client ID. Notifies other clients in the room.

**URL Parameters:**
- `{roomId}` - Required. The room ID to join.

**Request:**
```bash
POST /joinroom/abc12345
Content-Type: application/json

{
  "name": "Client Name"  // Optional
}
```

**Response:**
```json
{
  "roomId": "abc12345",
  "clientId": "def45678"
}
```

---

### DELETE /leaveroom/{roomId}/{clientId}
Removes a client from a room. Notifies other clients. Automatically deletes room if empty.

**URL Parameters:**
- `{roomId}` - Required. The room ID.
- `{clientId}` - Required. The client ID leaving the room.

**Request:**
```bash
DELETE /leaveroom/abc12345/xyz67890
```

**Response:**
```json
{
  "status": "left",
  "message": "Successfully left the room"
}
```

---

### GET /viewroom/{roomId}
Returns list of currently connected clients in the room.

**URL Parameters:**
- `{roomId}` - Required. The room ID.

**Request:**
```bash
GET /viewroom/abc12345
```

**Response:**
```json
{
  "roomId": "abc12345",
  "clients": [
    { "clientId": "xyz67890", "name": "Alice" },
    { "clientId": "def45678", "name": "Bob" }
  ]
}
```

---

### POST /signal/{roomId}/{clientId}
Sends a custom message to a target client in the same room.

**URL Parameters:**
- `{roomId}` - Required. The room ID.
- `{clientId}` - Required. The sender's client ID.

**Request:**
```bash
POST /signal/abc12345/xyz67890
Content-Type: application/json

{
  "to": "def45678",        // Required. Target client ID
  "type": "text",          // Required. Message type (any string)
  "payload": "Hello!"      // Required. Message payload (string or object)
}
```

**Response:**
```json
{
  "messageId": "msg-uuid",
  "status": "stored"
}
```

**Note:** Both sender and receiver must be in the same room. Cannot send to yourself.

---

### GET /room/{roomId}/{clientId}/turn-credentials
Returns TURN credentials for the given client and room. If `TURN_SECRET` is set, credentials are short-lived tokens; otherwise static `TURN_USERS` are used.

**URL Parameters:**
- `{roomId}` - Required. The room ID.
- `{clientId}` - Required. The client ID requesting credentials.

**Request:**
```bash
GET /room/abc12345/xyz67890/turn-credentials
```

**Response (example):**
```json
{
  "username": "1699999999:xyz67890",
  "credential": "hmac-signature-or-password",
  "urls": [
    "turn:your-public-ip:3479?transport=udp"
  ]
}
```

---

### POST /room/{roomId}/{clientId}/screen-share/start
Marks the given client as the active screen sharer for the room and notifies other clients over WebSocket.

**URL Parameters:**
- `{roomId}` - Required. The room ID.
- `{clientId}` - Required. The client starting screen share.

**Request:**
```bash
POST /room/abc12345/xyz67890/screen-share/start
```

**Response (example):**
```json
{
  "status": "started",
  "sharerId": "xyz67890"
}
```

---

### POST /room/{roomId}/{clientId}/screen-share/stop
Stops screen sharing for the given client and notifies other clients.

**URL Parameters:**
- `{roomId}` - Required. The room ID.
- `{clientId}` - Required. The client stopping screen share.

**Request:**
```bash
POST /room/abc12345/xyz67890/screen-share/stop
```

**Response (example):**
```json
{
  "status": "stopped",
  "sharerId": "xyz67890"
}
```

---

### GET /room/{roomId}/{clientId}/permissions
Returns the current media permissions (audio/video/screen-share, etc.) for all clients in the room from the perspective of the given client.

**URL Parameters:**
- `{roomId}` - Required. The room ID.
- `{clientId}` - Required. The client querying permissions.

**Request:**
```bash
GET /room/abc12345/host123/permissions
```

**Response (example):**
```json
{
  "roomId": "abc12345",
  "permissions": [
    {
      "clientId": "host123",
      "canAudio": true,
      "canVideo": true,
      "canScreenShare": true
    },
    {
      "clientId": "guest456",
      "canAudio": true,
      "canVideo": true,
      "canScreenShare": false
    }
  ]
}
```

---

### PUT /room/{roomId}/{clientId}/permissions
Updates per-client media permissions in a room. Typically called by the host to control who can use audio/video/screen-share.

**URL Parameters:**
- `{roomId}` - Required. The room ID.
- `{clientId}` - Required. The client whose permissions are being updated.

**Query Parameters:**
- `by` - Required. The host/client ID performing the update (must have permission).

**Request:**
```bash
PUT "/room/abc12345/guest456/permissions?by=host123"
Content-Type: application/json

{
  "canAudio": true,
  "canVideo": false,
  "canScreenShare": false
}
```

**Response (example):**
```json
{
  "roomId": "abc12345",
  "clientId": "guest456",
  "updatedBy": "host123",
  "permissions": {
    "canAudio": true,
    "canVideo": false,
    "canScreenShare": false
  }
}
```

---

### GET /health
Health check endpoint to verify server is running.

**Request:**
```bash
GET /health
```

**Response:**
```
OK
```

## Configuration

- `PORT`: Server port (default: 8080)
- `DATABASE_URL`: PostgreSQL connection string (set this to your own database; see `.env.example`)
- `STUN_PORT`: STUN server UDP port (default: 3478)
- `TURN_PORT`: TURN server UDP port (default: 3479, typically STUN port + 1)
- `TURN_PUBLIC_IP`: Public IP that TURN can be contacted by (e.g. your server’s public IP or `127.0.0.1` for local-only testing)
- `TURN_USERS`: Static TURN credentials as `username=password` or `user1=pass1,user2=pass2` (default: `turnuser=turnpass`). Used when `TURN_SECRET` is **not** set.
- `TURN_REALM`: TURN realm (default: `pion.ly`)
- `TURN_SECRET`: Optional shared secret for time-limited TURN credentials. If set, TURN will use token auth instead of `TURN_USERS`.

**Frontend (`.env.local`):** To use TURN from the browser, set `NEXT_PUBLIC_TURN_USERNAME` and `NEXT_PUBLIC_TURN_CREDENTIAL` to match one of the `TURN_USERS` entries (e.g. `turnuser` / `turnpass`). Optionally `NEXT_PUBLIC_STUN_URL` and `NEXT_PUBLIC_TURN_URL` for custom host:port.

## Running

```bash
go run main.go server.go
```
