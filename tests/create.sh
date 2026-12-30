#!/bin/bash
# POST /v1/uploads
source "$(dirname "$0")/lib.sh"
echo "create"

H=$(echo hello | sha)
create() { code -X POST "$URL/v1/uploads" -d "$1"; }

want "a good request" 201 "$(create "{\"sha256\": \"$H\", \"size\": 6, \"original_name\": \"a.jpg\"}")"
want "returns an ID" 26 "$(new_upload hello | tr -d '\n' | wc -c | tr -d ' ')"
want "exactly 200 MB" 201 "$(create "{\"sha256\": \"$H\", \"size\": 209715200, \"original_name\": \"a.jpg\"}")"
want "one byte over 200 MB" 400 "$(create "{\"sha256\": \"$H\", \"size\": 209715201, \"original_name\": \"a.jpg\"}")"
want "size 0" 400 "$(create "{\"sha256\": \"$H\", \"size\": 0, \"original_name\": \"a.jpg\"}")"
want "negative size" 400 "$(create "{\"sha256\": \"$H\", \"size\": -5, \"original_name\": \"a.jpg\"}")"
want "bad fingerprint" 400 "$(create '{"sha256": "abc", "size": 6, "original_name": "a.jpg"}')"
want "missing name" 400 "$(create "{\"sha256\": \"$H\", \"size\": 6}")"
want "empty object" 400 "$(create '{}')"
want "broken JSON" 400 "$(create '{oops')"

finish
