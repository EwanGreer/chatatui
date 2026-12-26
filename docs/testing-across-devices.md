# Testing Across Devices with ngrok

## Prerequisites

- [ngrok](https://ngrok.com/download) installed on the host machine
- The `chatatui` binary built on each client machine (`mise run build`)
- Docker on the host machine

## Setup

### 1. Start the server

On the host machine:

```bash
docker compose up -d
```

The server listens on `:8080`. After the test, tear it down with `docker compose down`.

### 2. Expose the server with ngrok

```bash
ngrok http 8080
```

Note the HTTPS URL from the output, e.g. `https://abc123.ngrok-free.app`.

### 3. Configure each client

On each machine, create `~/.chatatui.toml`:

```bash
./bin/chatatui init
```

Then set the server address in the file. All machines can use the same file:

```toml
server_addr = "https://abc123.ngrok-free.app"
```

### 4. Register a user on each machine

```bash
./bin/chatatui register alice
```

The command saves the API key on that machine, in `~/.chatatui-keys/abc123.ngrok-free.app/alice`.

### 5. Run the client

```bash
./bin/chatatui
```

To run two users on one machine, register both. Then start one client in each terminal, with `--user alice` and `--user bob`.

## Notes

- The ngrok URL changes each time you restart ngrok (on the free tier). When this happens, update `server_addr` on all client machines, and rename the key directory to the new address: `mv ~/.chatatui-keys/abc123.ngrok-free.app ~/.chatatui-keys/def456.ngrok-free.app`.
- ngrok's free tier displays a browser interstitial for the first HTTP request. This does not affect the TUI client.
- Registered users and rooms persist across server restarts. You only need to register once per user.
