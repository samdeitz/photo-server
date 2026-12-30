# photo-server

A self-hosted photo backup server written in Go. Photos upload in pieces, so a dropped connection picks up where it left off instead of starting over.

It is designed for an old home server with under 2 GB of RAM, so it stays small: one binary, a SQLite database, and no web framework.

> **Status: in progress.** The upload server works and is tested. The phone app comes next (see [Roadmap](#roadmap)).

## Highlights

- **Resumable uploads.** The server tracks how much of each photo it has, and the client can ask for that position at any time.
- **No duplicate transfers.** Clients send SHA-256 fingerprints first and upload only the photos the server lacks.
- **Crash-aware writes.** Each piece is flushed to disk before its progress is recorded, so the database never claims bytes that aren't there.
- **Verified photos.** A finished upload is stored only if its SHA-256 matches. If the server crashes before that step completes, it finishes the job at the next start.
- **Low memory use.** Uploads stream straight to disk. A 200 MB upload peaked at about 15 MB of memory in a local test.
- **Strict input checks.** Request bodies, photo sizes and list lengths are all capped, and a piece can't write past the size its upload declared.

## How an upload works

```mermaid
sequenceDiagram
    participant C as Client
    participant S as Server
    C->>S: POST /v1/photos/check (fingerprints)
    S-->>C: the ones it doesn't have
    C->>S: POST /v1/uploads (fingerprint, size, name)
    S-->>C: 201 with an upload ID
    C->>S: PATCH /v1/uploads/{id}, offset 0
    S-->>C: 204, new offset
    Note over C,S: connection drops
    C->>S: HEAD /v1/uploads/{id}
    S-->>C: 200, saved offset
    C->>S: PATCH /v1/uploads/{id}, from the saved offset
    Note over S: verify fingerprint, store photo
    S-->>C: 204, photo stored
```

If a client sends a piece from the wrong position, the server replies `409 Conflict` and writes nothing. The offset headers are modelled on the [tus](https://tus.io) resumable upload protocol, though this is not a full tus implementation.

## API

| Method and path | Purpose | Success |
|---|---|---|
| `GET /v1/status` | Number of stored photos | `200` |
| `POST /v1/photos/check` | Which of up to 500 fingerprints are missing | `200` |
| `POST /v1/uploads` | Start an upload of up to 200 MB | `201` |
| `PATCH /v1/uploads/{id}` | Send the next piece, starting at `Upload-Offset` | `204` |
| `HEAD /v1/uploads/{id}` | Bytes saved so far, and the total size | `200` |

See [API.md](API.md) for examples, fields and error codes.

## Run it

You need Go 1.26 or newer.

```bash
git clone https://github.com/samdeitz/photo-server.git
cd photo-server
go run .
```

| Flag | Default | Meaning |
|---|---|---|
| `-data` | `./data` | Folder for photos and the database |
| `-listen` | `127.0.0.1:8091` | Address to listen on |

Try an upload in two pieces from another terminal:

```bash
HASH=$(echo hello | sha256sum | cut -d' ' -f1)
curl -X POST http://127.0.0.1:8091/v1/uploads \
  -d "{\"sha256\": \"$HASH\", \"size\": 6, \"original_name\": \"hello.txt\"}"

ID=paste-the-id-here
printf 'hel'  | curl -i -X PATCH -H 'Upload-Offset: 0' --data-binary @- http://127.0.0.1:8091/v1/uploads/$ID
printf 'lo\n' | curl -i -X PATCH -H 'Upload-Offset: 3' --data-binary @- http://127.0.0.1:8091/v1/uploads/$ID
```

**Security:** there is no login yet. The server listens only on localhost by default and is meant to sit behind a private network such as Tailscale. Don't expose it to the internet.

## Tests

With the server running:

```bash
bash tests/all.sh
```

There is one script per endpoint. They cover normal use and failures such as wrong offsets, oversized pieces, malformed JSON and invalid fingerprints. `tests/finish.sh` starts its own temporary server, kills it with `kill -9` and checks that it recovers. One check also needs the `sqlite3` command and is skipped without it.

## Design notes

- **SQLite instead of a database server.** One program on one machine uses the data, so a library and a single file are enough. The driver is pure Go, so building needs no C compiler.
- **Write-ahead logging.** Reads can continue while an upload is being recorded.
- **Random upload IDs.** They come from `crypto/rand`, so they can't be guessed by counting.
- **Limits in the schema too.** A `CHECK` constraint stops saved progress from ever exceeding the declared size, even if the Go code has a bug.

## Roadmap

- [x] Check for missing photos
- [x] Resumable uploads
- [x] Verify the SHA-256 of finished uploads and move them into the library
- [ ] React Native (Expo) app with manual upload
- [ ] Login for viewing and deleting photos
- [ ] Sorting by date and place
- [ ] Weekly background sync
