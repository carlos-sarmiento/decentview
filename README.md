# Decent Shots

A single-binary dashboard for espresso shots from a Decent Espresso (DE1)
machine. The DE1 tablet uploads each finished shot directly to this server;
shots are stored in SQLite and browsable in a web UI with charts, search,
filters, shot comparison, and whole-dataset trend analytics.

No authentication, single user, by design. Run it behind a TLS reverse proxy.

## How it works

The DE1 app's **Upload to Visualizer** extension posts each finished shot as
`multipart/form-data` to a configurable host. Point it at this server instead
of visualizer.coffee and the shots land here. The ingest endpoint is
Visualizer-compatible: it accepts both the modern JSON payload and classic
Tcl `.shot` files, ignores the Basic-auth header, and answers
`200 {"id": N}`.

| Piece     | Choice                                                      |
| --------- | ----------------------------------------------------------- |
| Backend   | Go, `net/http`, single binary                               |
| Storage   | SQLite via `modernc.org/sqlite` (pure Go, no CGO)           |
| Frontend  | React + TypeScript + Vite, Astryx design system, ECharts    |
| Container | Alpine, static binary, runs as any non-root UID             |

## Machine setup

1. Create the DNS/proxy route to this server (e.g. `https://decent.example`).
2. In the DE1 app: Settings → App → Extensions → enable **Visualizer Upload**.
3. In the extension settings set the upload URL/host to your server. Enter any
   username and password — they are ignored.
4. Pull a shot. It appears on the dashboard.

## Importing shot history

Copy `de1plus/history/*.shot` off the tablet (USB/MTP or a file manager),
then either drag-and-drop the files onto the **Import** page, or:

```sh
for f in history/*.shot; do
  curl -fsS -F "file=@$f" https://decent.example/api/shots/upload
done
```

Duplicates are detected by content hash, so re-running an import is harmless.
Each shot is dated by its internal clock, not the upload time.

## API

| Method   | Path                        | Purpose                                        |
| -------- | --------------------------- | ---------------------------------------------- |
| `POST`   | `/api/shots/upload`         | Ingest a shot (multipart `file` or raw body)   |
| `GET`    | `/api/shots`                | List/search/filter/sort/paginate               |
| `DELETE` | `/api/shots`                | Remove shots in bulk from a JSON `ids` array   |
| `GET`    | `/api/shots/{id}`           | Full shot: series, profile, metadata           |
| `DELETE` | `/api/shots/{id}`           | Remove a shot                                  |
| `GET`    | `/api/filters`              | Distinct profiles/beans/grinders for dropdowns |
| `GET`    | `/api/analytics`            | Dataset totals + weekly trends                 |
| `GET`    | `/api/healthz`              | Liveness                                       |
| `GET`    | `/.well-known/openapi.json` | Public OpenAPI 3.1 document (`HEAD` too)       |

List query parameters: `q` (free text), `profile`, `bean`, `grinder`,
`from`/`to` (unix seconds), `min_enjoyment`, `sort`
(`clock|duration_sec|ratio|enjoyment|peak_pressure|drink_weight`), `dir`
(`asc|desc`), `limit`, `offset`.

## Development

```sh
# Backend (serves API on :8080)
go run ./cmd/decentd

# Frontend dev server (proxies /api to :8080)
cd web/app && npm install && npm run dev

# Tests
go test ./...

# Production build: frontend into web/dist, then embed into the binary
cd web/app && npm run build && cd ../.. && go build ./cmd/decentd
```

Environment variables: `DECENT_ADDR` (default `:8080`), `DECENT_DB`
(default `decent.db`).

## Container

```sh
docker build -t decent .
docker run -d -p 8080:8080 --user 1234:1234 -v /path/to/data:/data decent
```

The image runs as any UID (`--user`); only the `/data` volume must be
writable.
