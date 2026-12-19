# decentview

A single-binary dashboard for espresso shots from a Decent Espresso (DE1)
machine. The DE1 tablet uploads each finished shot directly to this server;
shots are stored in SQLite and browsable in a web UI (titled "Decent Shots")
with charts, search, filters, shot comparison, and whole-dataset trend
analytics.

## Security model: no authentication

decentview has **no authentication or authorization**, by design: it is a
single-user tool. Anyone who can reach the port can read every shot, read
the upload history, upload shots, and delete shots. The ingest endpoint
accepts and ignores whatever username and password the DE1 sends.

Run it only on a trusted network, or behind a reverse proxy that terminates
TLS and enforces authentication. Do not expose it directly to the internet.
If the proxy requires authentication, the DE1's uploads must still be able
to reach `/api/shots/upload` (for example through a separate, network-
restricted route).

Within that model, the server limits what a hostile web page or a curious
reader of the upload history can do:

- Requests for host names not listed in `DECENT_ALLOWED_HOSTS` get `421`,
  which stops DNS-rebinding pages from reading the API (see
  [Development](#development)).
- Cross-site browser requests that change state (`POST`, `DELETE`) are
  refused with `403` (Go's `http.CrossOriginProtection`: `Sec-Fetch-Site`
  and `Origin` checks). The DE1 tablet and `curl` send neither header and
  are unaffected.
- Responses forbid framing and MIME sniffing and send
  `Referrer-Policy: same-origin`.
- Uploads are limited to 2 MiB (real shots are 30-60 KB). Parse errors
  are logged; clients get a generic message.
- Shot uploads include the tablet's settings: the owner's name, Bluetooth
  addresses, the machine serial number and the Decent account login.
  Payloads are not logged. The upload history keeps a copy with those
  fields blanked, for 30 days for imported shots and 7 days for rejected,
  duplicate or failed uploads, capped at 64 MiB of payloads and 2,000
  history rows. Shots themselves are never pruned. Payloads stored by older
  versions are redacted once on first start.

## Quick start

Requirements: Git and Docker.

```sh
git clone https://github.com/carlos-sarmiento/decentview.git
cd decentview
docker build -t decentview .
mkdir -p data
docker run -d --name decentview \
  --user "$(id -u):$(id -g)" \
  -p 127.0.0.1:8080:8080 \
  -v "$PWD/data:/data" \
  -e DECENT_ALLOWED_HOSTS=localhost \
  decentview
```

Open <http://localhost:8080>. The database is written to `data/decent.db`.
The container runs as any non-root UID; only `/data` must be writable by
that UID. The example binds to localhost only; publish the port more widely
only on a trusted network (see above).

## How it works

The DE1 app's **Upload to Visualizer** extension posts each finished shot as
`multipart/form-data` to a configurable host. Point it at this server instead
of [visualizer.coffee](https://visualizer.coffee) and the shots land here. The
ingest endpoint is Visualizer-compatible: it accepts both the modern JSON
payload and classic Tcl `.shot` files, ignores the Basic-auth header, and
answers `200 {"id": N}`.

| Piece     | Choice                                                      |
| --------- | ----------------------------------------------------------- |
| Backend   | Go, `net/http`, single binary                               |
| Storage   | SQLite via `modernc.org/sqlite` (pure Go, no CGO)           |
| Frontend  | React + TypeScript + Vite, Astryx design system, ECharts    |
| Container | Alpine, static binary, runs as any non-root UID             |

## Machine setup

1. Make the server reachable from the DE1 tablet (for example
   `https://decent.example` behind your reverse proxy, or the server's
   address on your LAN).
2. In the DE1 app: Settings → App → Extensions → enable **Visualizer Upload**.
3. In the extension settings set the upload URL/host to your server. Enter any
   username and password; they are ignored.
4. Pull a shot. It appears on the dashboard.

## Importing shot history

Copy `de1plus/history/*.shot` off the tablet (USB/MTP or a file manager),
then either drag-and-drop the files onto the **Import** page, or:

```sh
for f in history/*.shot; do
  curl -fsS -F "file=@$f" http://localhost:8080/api/shots/upload
done
```

Duplicates are detected by content hash, so re-running an import is harmless.
Each shot is dated by its internal clock, not the upload time.

Every upload attempt, including its full raw payload, is written to the
server log and kept in the `uploads` table so it can be inspected or
replayed later.

## API

| Method   | Path                          | Purpose                                        |
| -------- | ----------------------------- | ---------------------------------------------- |
| `POST`   | `/api/shots/upload`           | Ingest a shot (multipart `file` or raw body)   |
| `GET`    | `/api/shots`                  | List/search/filter/sort/paginate               |
| `DELETE` | `/api/shots`                  | Remove shots in bulk from a JSON `ids` array   |
| `GET`    | `/api/shots/{id}`             | Full shot: series, profile, metadata           |
| `DELETE` | `/api/shots/{id}`             | Remove a shot                                  |
| `GET`    | `/api/uploads`                | Recent upload attempts and their outcomes      |
| `GET`    | `/api/uploads/{id}/payload`   | Raw payload of one upload attempt              |
| `GET`    | `/api/filters`                | Distinct profiles/beans/grinders for dropdowns |
| `GET`    | `/api/analytics`              | Dataset totals + bucketed trends               |
| `GET`    | `/api/healthz`                | Liveness                                       |
| `GET`    | `/.well-known/openapi.json`   | OpenAPI 3.1 document (`HEAD` too)              |

List query parameters: `q` (free text), `profile`, `bean`, `grinder`,
`from`/`to` (unix seconds), `min_enjoyment`, `sort`
(`clock|duration_sec|ratio|enjoyment|peak_pressure|drink_weight`), `dir`
(`asc|desc`), `limit`, `offset`.

## Development

Requirements: Go (the version in `go.mod`) and Node.js 20.19+ or 22.12+
with npm.

```sh
# Backend (serves API on :8080)
DECENT_ALLOWED_HOSTS=localhost go run ./cmd/decentd

# Frontend dev server (proxies /api to :8080)
cd web/app && npm ci && npm run dev

# Checks (the same ones CI runs)
go vet ./... && go test ./...
cd web/app && npx tsc -b && npm run lint && npm run build

# Production build: frontend into web/dist, then embed into the binary
cd web/app && npm ci && npm run build && cd ../.. && go build ./cmd/decentd
```

Environment variables: `DECENT_ADDR` (default `:8080`), `DECENT_DB`
(default `decent.db`), and the required `DECENT_ALLOWED_HOSTS`.

`DECENT_ALLOWED_HOSTS` is a comma-separated list of the host names the
server is reached by, for example `decent.example`. Requests for any other
name get `421`, which stops DNS-rebinding pages from reading the API.
IP-literal hosts (such as `192.168.1.20:8080`) and `localhost` are always
accepted, and `/api/healthz` answers under any name. `*` disables the
check. The server refuses to start without it. For local development use
`DECENT_ALLOWED_HOSTS=localhost`.


## Acknowledgements and trademarks

The parser's test fixtures in `internal/parser/testdata` come from the test
suite of [Visualizer](https://github.com/miharekar/visualizer) by Miha Rekar,
used under the MIT licence; see
[`internal/parser/testdata/NOTICE.md`](internal/parser/testdata/NOTICE.md).
The upload API mirrors Visualizer's so the DE1's existing extension can
target this server.

"Decent", "Decent Espresso" and "DE1" are trademarks of Decent Espresso.
This project is not affiliated with or endorsed by Decent Espresso or by
Visualizer.

## Security

See [SECURITY.md](SECURITY.md) to report a vulnerability.

## Licence

Copyright (C) 2026 Carlos G. Sarmiento.

decentview is free software: you can redistribute it and/or modify it under
the terms of the GNU Affero General Public License as published by the Free
Software Foundation, either version 3 of the License, or (at your option)
any later version (`AGPL-3.0-or-later`). See [LICENSE](LICENSE).

The test fixtures in `internal/parser/testdata` remain under their original
MIT licence.
