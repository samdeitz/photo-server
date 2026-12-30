# API

All paths start with `/v1`, so a future version can change the format without breaking older clients. Request and response bodies are JSON, except for photo bytes. Errors are a short plain-text message with a status code.

There is no login yet, so keep the server on a private network.

The examples use the local address, `http://127.0.0.1:8091`. Run them in order in one terminal to upload a small test file:

```bash
URL=http://127.0.0.1:8091
echo hello > hello.txt
HASH=$(sha256sum hello.txt | cut -d' ' -f1)
```

## Uploading a photo, start to finish

1. Work out the photo's SHA-256 fingerprint.
2. `POST /v1/photos/check` to see whether the server already has it.
3. `POST /v1/uploads` to announce it and get an upload ID.
4. `PATCH /v1/uploads/{id}` with each piece, until every byte is sent.
5. If anything goes wrong, `HEAD /v1/uploads/{id}` says where to continue.

Fingerprints are always 64 lowercase hexadecimal characters.

## GET /v1/status

Returns the number of stored photos.

```bash
curl $URL/v1/status
```

```json
{"photos": 12}
```

## POST /v1/photos/check

Returns the fingerprints the server doesn't have, in the order they were sent.

```bash
curl -X POST $URL/v1/photos/check -d "{\"sha256\": [\"$HASH\"]}"
```

```json
{"missing":["5891b5b5..."]}
```

| Status | Meaning |
|---|---|
| `200` | Success. `missing` is an empty list if the server has them all |
| `400` | Broken JSON, more than 500 fingerprints, or an invalid one |

## POST /v1/uploads

Announces one photo. No photo bytes are sent yet.

| Field | Type | Rules |
|---|---|---|
| `sha256` | string | Fingerprint of the whole file |
| `size` | number | Size in bytes, from 1 to 209715200 (200 MB) |
| `original_name` | string | Required. Kept for display, never used as a path |

```bash
curl -X POST $URL/v1/uploads \
  -d "{\"sha256\": \"$HASH\", \"size\": 6, \"original_name\": \"hello.txt\"}"
```

```json
{"id":"FZBKDCEWNGELG7JF2LHZSQ36RC"}
```

| Status | Meaning |
|---|---|
| `201` | Created. Use the `id` in the next requests |
| `400` | Broken JSON, or a missing or invalid field |

## PATCH /v1/uploads/{id}

Sends the next piece as raw bytes in the body. Pieces can be any size, up to what is left of the photo. This sends the file in two pieces of 3 bytes:

```bash
ID=paste-the-id-here
head -c 3 hello.txt | curl -i -X PATCH -H 'Upload-Offset: 0' --data-binary @- $URL/v1/uploads/$ID
tail -c +4 hello.txt | curl -i -X PATCH -H 'Upload-Offset: 3' --data-binary @- $URL/v1/uploads/$ID
```

| Request header | Meaning |
|---|---|
| `Upload-Offset` | Position of the piece's first byte. Must equal the number of bytes already saved |

| Status | Meaning | What the client should do |
|---|---|---|
| `204` | Piece saved. `Upload-Offset` holds the new position | Send the next piece, or stop if it equals the size |
| `400` | Missing or invalid `Upload-Offset` | Fix the request |
| `404` | No such upload | See below |
| `409` | Wrong position. Nothing was written | Send `HEAD`, then continue from there |
| `422` | The finished file doesn't match its fingerprint. The upload was deleted | Start again with `POST /v1/uploads` |
| `500` | The piece couldn't be saved, or the finish step failed | Send `HEAD`, then continue from there |

The last piece also triggers the finish step, so its `204` means the photo is verified and stored.

**If every byte is saved but the finish step failed,** send an empty `PATCH` with `Upload-Offset` equal to the full size. It runs the finish step again.

**If an upload that existed now gives `404`,** it may have finished while the reply was lost. Ask `POST /v1/photos/check` before uploading it again.

## HEAD /v1/uploads/{id}

Returns the progress of an unfinished upload in headers, with no body. Try it between the two pieces above:

```bash
curl -I $URL/v1/uploads/$ID
```

| Response header | Meaning |
|---|---|
| `Upload-Offset` | Bytes saved so far, which is where to continue |
| `Upload-Length` | Total size of the photo |

| Status | Meaning |
|---|---|
| `200` | The upload exists |
| `404` | Unknown ID, or the upload has finished |
