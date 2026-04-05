# 🔐 Auth & Room API Documentation

This guide explains how to use the authentication system and how it integrates with the room/signalling system in **Signalling_v2**.

## 📍 Base URL
`http://localhost:8080`

---

## 🗂️ User Model

Most authenticating endpoints return a `User` JSON object:

```json
{
  "id": "uuid-string",
  "email": "user@example.com",
  "emailVerified": false,
  "countryCode": "US",
  "phone": "1234567890",
  "phoneVerified": false,
  "firstName": "John",
  "lastName": "Doe",
  "avatarUrl": "https://example.com/avatar.jpg",
  "role": "user",
  "isActive": true,
  "isBanned": false,
  "bannedReason": null,
  "lastLoginAt": "2023-10-01T12:00:00Z",
  "createdAt": "2023-10-01T12:00:00Z",
  "updatedAt": "2023-10-01T12:00:00Z"
}
```

---

## 💎 Auth Endpoints

### 1. Signup (Email/Password)
Creates a new account and returns tokens.
- **URL**: `/auth/signup`
- **Method**: `POST`
- **Body**:
```json
{
  "email": "user@example.com",
  "password": "StrongPassword123!",
  "firstName": "John",
  "lastName": "Doe"
}
```
- **Response (200 OK)**:
```json
{
  "accessToken": "JWT_HEADER.PAYLOAD.SIGNATURE",
  "refreshToken": "RAW_REFRESH_TOKEN",
  "expiresIn": 900,
  "tokenType": "Bearer",
  "user": { /* User Object */ }
}
```

### 2. Login (Email/Password)
Authenticates an existing user and returns tokens.
- **URL**: `/auth/login`
- **Method**: `POST`
- **Body**:
```json
{
  "email": "user@example.com",
  "password": "StrongPassword123!"
}
```
- **Response (200 OK)**: Same as Signup.

### 3. Google Login / Signup
Authenticates using a Google ID Token. Acts as both Signup and Login.
- **URL**: `/auth/google`
- **Method**: `POST`
- **Body**:
```json
{
  "idToken": "GOOGLE_ID_TOKEN_HERE"
}
```
- **Response (200 OK)**: Same as Signup.

### 4. Refresh Token
Exchanges an old Refresh Token for a new pair (Token Rotation).
- **URL**: `/auth/refresh`
- **Method**: `POST`
- **Body**:
```json
{
  "refreshToken": "YOUR_RAW_REFRESH_TOKEN"
}
```
- **Response (200 OK)**: Same as Signup.

### 5. Get My Profile
- **URL**: `/auth/me`
- **Method**: `GET`
- **Header**: `Authorization: Bearer <ACCESS_TOKEN>`
- **Response (200 OK)**:
```json
{
  "user": { /* User Object */ },
  "providers": ["google"]
}
```

### 6. Update My Profile
- **URL**: `/auth/me`
- **Method**: `PATCH`
- **Header**: `Authorization: Bearer <ACCESS_TOKEN>`
- **Body** (all fields optional):
```json
{
  "firstName": "Johnny",
  "lastName": "Updated",
  "avatarUrl": "https://example.com/photo.jpg",
  "countryCode": "US",
  "phone": "1234567890"
}
```
- **Response (200 OK)**:
```json
{
  "user": { /* Updated User Object */ }
}
```

### 7. Change Password
- **URL**: `/auth/me/password`
- **Method**: `PATCH`
- **Header**: `Authorization: Bearer <ACCESS_TOKEN>`
- **Body**:
```json
{
  "oldPassword": "CurrentPassword123!",
  "newPassword": "NewSecurePassword456!"
}
```
- **Response (200 OK)**:
```json
{
  "message": "password updated; all other sessions revoked"
}
```

### 8. Logout (Single Device)
- **URL**: `/auth/logout`
- **Method**: `POST`
- **Body**:
```json
{
  "refreshToken": "YOUR_RAW_REFRESH_TOKEN"
}
```
- **Response (200 OK)**:
```json
{
  "message": "logged out successfully"
}
```

### 9. Logout All Devices
- **URL**: `/auth/logout-all`
- **Method**: `POST`
- **Header**: `Authorization: Bearer <ACCESS_TOKEN>`
- **Response (200 OK)**:
```json
{
  "message": "all sessions revoked"
}
```

---

## 🔑 Token Details
- **Access Token**: Short-lived (default 15 mins). Use in `Authorization: Bearer <token>` header.
- **Refresh Token**: Long-lived (default 30 days). Use only for `/auth/refresh` or `/auth/logout`.
- **Token Rotation**: Every `/auth/refresh` call revokes the old refresh token and issues a new one.

---

## 🏠 Room Endpoints (Auth Required)

> **All room management endpoints require `Authorization: Bearer <ACCESS_TOKEN>` header.**
> The backend automatically extracts the user's identity (name, avatar) from the JWT claims.

### 1. Create Room
Creates a new room. The caller becomes the host.
- **URL**: `/createroom`
- **Method**: `POST`
- **Header**: `Authorization: Bearer <ACCESS_TOKEN>`
- **Body** (optional):
```json
{
  "name": "Custom Display Name"
}
```
> If `name` is omitted, the backend uses `firstName + lastName` from your user profile.

- **Response (200 OK)**:
```json
{
  "roomId": "abc12345",
  "clientId": "def67890"
}
```

### 2. Join Room
Joins an existing room as a participant.
- **URL**: `/joinroom/{roomId}`
- **Method**: `POST`
- **Header**: `Authorization: Bearer <ACCESS_TOKEN>`
- **Body** (optional):
```json
{
  "name": "Custom Display Name"
}
```
> If `name` is omitted, the backend uses `firstName + lastName` from your user profile.

- **Response (200 OK)**:
```json
{
  "roomId": "abc12345",
  "clientId": "xyz99999"
}
```

### 3. View Room
Returns all participants, including their names and avatar URLs.
- **URL**: `/viewroom/{roomId}`
- **Method**: `GET`
- **Header**: `Authorization: Bearer <ACCESS_TOKEN>`
- **Response (200 OK)**:
```json
{
  "roomId": "abc12345",
  "hostId": "def67890",
  "clients": [
    {
      "clientId": "def67890",
      "name": "John Doe",
      "avatarUrl": "https://example.com/avatar.jpg"
    },
    {
      "clientId": "xyz99999",
      "name": "Jane Smith",
      "avatarUrl": ""
    }
  ]
}
```

### 4. Leave Room
Removes a client from the room.
- **URL**: `/leaveroom/{roomId}/{clientId}`
- **Method**: `DELETE`
- **Header**: `Authorization: Bearer <ACCESS_TOKEN>`
- **Response (200 OK)**:
```json
{
  "status": "left",
  "message": "Successfully left the room"
}
```

---

## 🔌 WebSocket Authentication

WebSocket connections **require a valid JWT access token** passed as a query parameter:

```
ws://localhost:8080/ws/{roomId}/{clientId}?token=<ACCESS_TOKEN>
```

### Frontend Example (JavaScript)
```javascript
const token = localStorage.getItem("accessToken");
const ws = new WebSocket(
  `wss://your-server.com/ws/${roomId}/${clientId}?token=${token}`
);
```

### Error Responses
| Status | Response | Meaning |
|--------|----------|---------|
| 401 | `{"error":"token query parameter required"}` | No `?token=` provided |
| 401 | `{"error":"invalid or expired token"}` | JWT is invalid or expired |

> If the token expires during an active WebSocket session, the existing connection remains open. The token is only validated at upgrade time.

---

## 📡 WebSocket Join Notification

When a new participant joins a room, all existing participants receive a WebSocket message with the new participant's avatar:

```json
{
  "type": "signal",
  "from": "server",
  "to": "<existingClientId>",
  "payload": {
    "action": "join",
    "newClientId": "xyz99999",
    "newClientName": "Jane Smith",
    "newClientAvatar": "https://example.com/avatar.jpg"
  }
}
```

---

## 🔄 Typical Frontend Flow

1. **Sign up / Login** → Store `accessToken` and `refreshToken`
2. **Create or Join room** → Send `Authorization: Bearer <accessToken>` header  
   → Receive `roomId` + `clientId`
3. **Connect WebSocket** → `ws://server/ws/{roomId}/{clientId}?token={accessToken}`
4. **View room** → `GET /viewroom/{roomId}` with Bearer token — shows all participants with avatars
5. **Refresh token** → When `accessToken` expires (`expiresIn` seconds), call `/auth/refresh`
6. **Leave room** → `DELETE /leaveroom/{roomId}/{clientId}` with `Authorization: Bearer <accessToken>` header
