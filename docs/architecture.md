# Architecture

## Client-Server Data Flow

```mermaid
sequenceDiagram
    participant Client as TUI Client
    participant API as HTTP API
    participant Hub as Hub
    participant Room as Room
    participant DB as Postgres

    Note over Client,DB: Registration & Setup
    Client->>API: POST /register {name}
    API->>DB: Create user (hashed API key)
    DB-->>API: User
    API-->>Client: {api_key}

    Note over Client,DB: Fetching & creating rooms
    Client->>API: GET /rooms (API key header)
    API->>DB: List rooms
    DB-->>API: Rooms[]
    API-->>Client: [{id, name}]
    Client->>API: POST /rooms {name} (API key header)
    API->>DB: Create room
    API-->>Client: {id, name}

    Note over Client,DB: Joining a Room
    Client->>API: WS /ws/{roomID} (API key header)
    API->>DB: GetRoom(roomID)
    DB-->>API: Room
    API->>DB: AddMember(room, user)
    API->>Hub: Join(roomID, client)
    Hub-->>API: Room
    API->>DB: GetMessageHistory(roomID, limit)
    DB-->>API: Messages
    API-->>Client: Historical messages

    Note over Client,DB: Sending Messages
    Client->>Room: Send message (WebSocket)
    Room->>DB: Create message
    Room->>Room: Broadcast to other clients (worker pool)
    Room-->>Client: Message (to other clients)

    Note over Client,DB: Disconnect
    Client->>API: Close WebSocket
    API->>Hub: Leave(room, client)
    Hub->>Hub: Last client gone: delete room, stop its worker pool
```

## Components

| Component | Location | Description |
|-----------|----------|-------------|
| TUI Client | `internal/client/ui/` | Bubble Tea terminal UI |
| HTTP API | `internal/server/api/` | Chi router with REST + WebSocket endpoints |
| Hub | `internal/server/hub/hub.go` | Manages all rooms, thread-safe |
| Room | `internal/server/hub/room.go` | Manages clients in a room, broadcasts messages |
| Client | `internal/server/hub/client.go` | WebSocket read/write pumps per connection |
| Service | `internal/service/` | Business logic between API and repositories |
| Postgres | `internal/repository/` | GORM persistence layer (users, rooms, messages) |
| Middleware | `internal/middleware/` | API-key auth and Redis-backed rate limiting |
