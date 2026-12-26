# Chatatui

A terminal TUI based real time chat app.

## Set up the TUI client

You need:

- [Go](https://go.dev/dl/) 1.26 or later
- The address of a chatatui server. If you do not have one, [start a local server](#start-a-local-server) first.

### 1. Install

```bash
go install github.com/EwanGreer/chatatui@main
```

Use `@main`, not `@latest`. The v0.3.0 release is older than this guide and does not read `server_addr`.

If your shell cannot find `chatatui`, add `$(go env GOPATH)/bin` to your `PATH`.

### 2. Set the server address

```bash
chatatui init
```

This command creates `~/.chatatui.toml`. Open the file and set `server_addr`. For a local server, keep the default.

```toml
server_addr = "https://chat.example.com"
```

- Do not put a `/` at the end of the address.
- Without `https://`, the client uses HTTP and sends your API key without encryption.
- Ignore the `[server]` section. Only the server uses it.

### 3. Register

```bash
chatatui register <name>
```

Use 3 to 24 letters, digits, hyphens or underscores for the name. The command saves your API key in the file `~/.chatatui-keys/<server>/<name>`. The key is not in `~/.chatatui.toml`, so you can use the same config file on all your devices.

- Keep a copy of the key file. The server cannot give you the key again.
- Do not publish the key file. A person who has the key can chat as you.
- To use the same name on a second device, copy the file to the same path on that device.

If your `~/.chatatui.toml` is from an older version and contains an `api_key`, it still works. To move the key, put it in the file `~/.chatatui-keys/<server>/<name>` and delete the `api_key` line. In `<server>`, leave out `http://` or `https://`, and write `_` for each `:` and `/`, for example `localhost_8080`.

### 4. Start

```bash
chatatui
```

The client opens the first room in the list. Type a message and press `Enter` to send it.

If this device has more than one user for the server, select one with `--user`. To chat between two users on one device, register both, then start one client in each terminal:

```bash
chatatui --user alice
chatatui --user bob
```

The bar at the bottom shows the keys. The letter keys, such as `n` for a new room and `p` for your profile, work only in the room list. Press `Tab` to go there from the message box.

If the room list shows an error:

- `server returned 401`: the server does not know your API key. Do step 3 again.
- `connection refused`: no server answers at `server_addr`. Make sure that the address is correct and that the server is on.

## Start a local server

You need Git and Docker.

```bash
git clone https://github.com/EwanGreer/chatatui
cd chatatui
docker compose up -d
```

The first start takes some minutes. The server is ready when `curl localhost:8080/up` prints a dot. Then go to [step 1](#1-install).

This is a development setup with default passwords and an open debug port. Use it only on a network that you trust.

## Upgrade a server from v0.3.0

User names are now unique, and `ewan` and `Ewan` are the same name. If the database has two such users, the server stops at the start with this error:

```
could not create unique index "idx_users_name_lower"
```

Make a backup of the database. Then run this SQL and start the server again:

```sql
UPDATE users SET name = name || '-' || right(id::text, 6)
WHERE id IN (
  SELECT id FROM (
    SELECT id, row_number() OVER (PARTITION BY lower(name) ORDER BY id) AS n FROM users
  ) t WHERE n > 1
);
```

The first user keeps the name. Each later user gets a hyphen and six characters at the end, for example `Ewan-2b0f39`. The API keys do not change, so all users can still connect.
