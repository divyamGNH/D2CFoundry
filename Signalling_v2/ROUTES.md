# 🚀 Signalling_v2 API Routes

This document lists all available API endpoints in the Signalling_v2 server.

---

## 🔐 Authentication Endpoints (`/auth`)

All auth endpoints handle user identity, sessions, and profile management.

| Method | Endpoint | Description | Auth Required |
| :--- | :--- | :--- | :--- |
| `POST` | `/auth/signup` | Create a new user account (email/password). | No |
| `POST` | `/auth/login` | Log in and get access/refresh tokens. | No |
| `POST` | `/auth/google` | Log in using a Google ID Token. | No |
| `POST` | `/auth/refresh` | Exchange a refresh token for a new access token (rotation). | No |
| `POST` | `/auth/logout` | Revoke a single refresh token (session). | No |
| `POST` | `/auth/logout-all` | Revoke all active sessions for the user. | **Bearer JWT** |
| `GET` | `/auth/me` | Fetch detailed profile of the authenticated user. | **Bearer JWT** |
| `PATCH` | `/auth/me` | Update profile fields (name, avatar, phone, etc.). | **Bearer JWT** |
| `PATCH` | `/auth/me/password` | Securely change the user's password. | **Bearer JWT** |

---

## 🏠 Room Management

Endpoints for creating, joining, and viewing call rooms.

| Method | Endpoint | Description |
| :--- | :--- | :--- |
| `POST` | `/createroom` | Create a new room; returns `roomId` and `clientId` (host). |
| `POST` | `/joinroom/{roomId}` | Join an existing room; returns a new `clientId`. |
| `GET` | `/viewroom/{roomId}` | List all clients currently in the room and the `hostId`. |
| `DELETE` | `/leaveroom/{roomId}/{clientId}` | Gracefully leave a room; handles host transfer if host leaves. |

---

## 🎥 Media & Permissions

| Method | Endpoint | Description |
| :--- | :--- | :--- |
| `GET` | `/room/{roomId}/{clientId}/turn-credentials` | Get time-limited credentials for the TURN server. |
| `POST` | `/room/{roomId}/{clientId}/screen-share/start` | Start sharing screen (only one sharer per room allowed). |
| `POST` | `/room/{roomId}/{clientId}/screen-share/stop` | End the current screen share session. |
| `GET` | `/room/{roomId}/{clientId}/permissions` | View current media/sharing permissions for a specific client. |
| `PUT` | `/room/{roomId}/{clientId}/permissions` | Update permissions (e.g., enable/disable client's audio/video). |

---

## 💬 Signaling & Communication

| Method | Endpoint | Description |
| :--- | :--- | :--- |
| `WS` | `/ws/{roomId}/{clientId}` | **Main WebSocket Endpoint** for real-time signaling (SFU, SDP, ICE). |
| `POST` | `/signal/{roomId}/{clientId}` | Send a manual signal to a client (HTTP fallback). |
| `GET` | `/viewroom/{roomId}/{clientId}` | Fetch all undelivered signals (Polling fallback). |
| `GET` | `/health` | Server health check (returns "OK"). |

---

## 🛠️ Usage Notes:

1.  **Authorization Header**: For protected `/auth` routes, include the JWT in the header:
    `Authorization: Bearer <your_access_token>`
2.  **CORS**: All origins are currently allowed (`*`) for development.
3.  **WebSocket SFU Types**: The WebSocket hub supports `sfu-join`, `sfu-offer`, `sfu-answer`, `sfu-ice`, `sfu-subscribe`, and `sfu-unsubscribe`.
