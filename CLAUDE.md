# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Overview

Chatatui is a terminal-based real-time chat application built in Go. It consists of two components:
- **Server**: HTTP API (REST + WebSocket) with Postgres persistence and Redis-backed rate limiting
- **Client**: Terminal UI client using Bubble Tea

## Commands

```bash
# Build the binary to ./bin/chatatui
mise run build

# Register a development user (the key goes to ~/.chatatui-keys/localhost_8080/, not into the repo)
mise run dev register <name>

# Run the TUI client (uses dev-config.toml)
mise run dev

# Run it as one of several registered users; use one terminal for each user to chat between them
mise run dev --user <name>

# Run the TUI client with debug logging (creates debug.log)
DEBUG=1 mise run dev

# Cut a release: tag origin/main and push the tag (interactive, needs a terminal)
mise run release
```

CLI subcommands (via `./bin/chatatui`):
- Root command runs the TUI client; `--user <name>` selects the user if the device has more than one for the server
- `init` creates `~/.chatatui.toml`
- `register <name>` registers a user and saves the API key to `~/.chatatui-keys/<server>/<name>`
- `serve` starts the server

## Dev servers

Always run a dev server in Docker, including a throwaway one for a test, so that `docker ps` finds every server:

```bash
# Start the server, the database and Redis (listens on :8080)
docker compose up -d

# Tear them down (keeps the dev database, but -v deletes it)
docker compose down
```

Always tear a server down after use. The work is done only when `docker ps` no longer shows the servers that you started.

Start a throwaway container with `docker run --rm` and end it with `docker stop`. This also deletes its unnamed volume, which `docker rm` leaves behind.

## Architecture

### Server (`internal/server/`)
- **server.go**: HTTP server wrapper with graceful shutdown
- **api/**: Chi router and handlers
  - `handler.go`: route setup and middleware wiring (Logger, Recoverer, Heartbeat, API-key auth, rate limiting)
  - `register_handler.go`: `POST /register`
  - `rooms_handler.go`: `GET /rooms`, `POST /rooms`, `GET /rooms/{roomID}/members` (each member's public profile and presence, for the TUI's `m` members page), `GET /rooms/{roomID}/presence` (SSE: `{"name":"online"}` for every member, then for each change)
  - `profile_handler.go`: `GET /users/me`, `PUT /users/me` (the caller's own profile)
  - `ws_handler.go`: `GET /ws/{roomID}` WebSocket endpoint
  - `errors.go`: JSON error responses
- **hub/**: in-memory real-time core
  - `hub.go`: room registry, and presence: a user is online while they have a WebSocket open to any room
  - `room.go`: per-room client management and message broadcast
  - `client.go`: WebSocket read/write pumps per connection
  - `message.go`: wire message types
  - `broadcast_pool.go`: worker pool fan-out for large rooms

### Service (`internal/service/`)
- **chat.go**: business logic (rooms, members, message history, persistence)
- **user.go**: registration; turns the repository's `ErrDuplicateName` (from the unique index on `lower(name)`) into `ErrNameTaken`

### Repository (`internal/repository/`)
- **postgres.go**: GORM Postgres connection and auto-migration
- **models.go**: shared base model (UUIDv7, soft delete)
- **user.go**, **room.go**, **message.go**: GORM models and repositories

### Middleware (`internal/middleware/`)
- **auth.go**: API-key bearer authentication
- **ratelimit.go**: per-user Redis-backed rate limiting

### Rate limit (`internal/ratelimit/`)
- **fixed_window.go**: in-memory fixed-window limiter; the WebSocket handler gives each connection its own one, through the `hub.MessageLimiter` interface

### Client (`internal/client/ui/`)
Bubble Tea model (`model.go`), commands (`commands.go`), update (`update.go`), view (`view.go`), styles (`styles.go`)

### CLI (`cmd/`)
Cobra commands: `root.go` (TUI client), `init.go`, `register.go`, `serve.go`. `keys.go` saves and loads API keys.

## Key Dependencies

- **github.com/charmbracelet/bubbletea** (+ `bubbles`): TUI framework, v1
- **charm.land/lipgloss/v2**: styles. Bubbles v0.21 style fields take Lip Gloss v1 styles, so `model.go` also imports v1 for `textinput.PromptStyle`
- **github.com/go-chi/chi/v5**: HTTP router
- **github.com/coder/websocket**: WebSocket library
- **gorm.io/gorm** + **gorm.io/driver/postgres**: ORM and database
- **github.com/redis/go-redis/v9** + **github.com/EwanGreer/cache**: rate limiting
- **github.com/spf13/cobra** + **github.com/spf13/viper**: CLI and config
- **github.com/testcontainers/testcontainers-go/modules/postgres**: integration tests

## Configuration

Config file: `$HOME/.chatatui.toml` (TOML format, loaded via Viper).

- Client settings at the top level: `server_addr`
- API keys are not in the config file, because people share it between devices. The client uses the first of: the key file of `--user`, `api_key` (from `CHATATUI_API_KEY` or an old config file), the only key file for the server
- Server settings under `[server]`: `addr`, `database_dsn`, `redis_url`, `message_history_limit`, `room_list_limit`, `rate_limit_requests`, `rate_limit_window_secs`, `message_rate_limit`, `message_rate_window_secs` (WebSocket messages per connection), `default_channel` (room created on `serve` if missing; default `General`)
