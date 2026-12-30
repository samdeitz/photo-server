#!/bin/bash
# What happens after the last piece: verify, record, and recover from a crash
# Starts its own server with an empty temporary data folder, so ./data isn't touched
cd "$(dirname "$0")/.." || exit 1
echo "finish"

PORT=${PORT:-8092}
URL=http://127.0.0.1:$PORT
TMP=$(mktemp -d)
DATA=$TMP/data
trap 'kill $PID 2>/dev/null; rm -rf "$TMP"' EXIT   # tidy up when the script ends

go build -o "$TMP/server" . || exit 1

start() {
	"$TMP/server" -data "$DATA" -listen "127.0.0.1:$PORT" >>"$TMP/log" 2>&1 &
	PID=$!
	for _ in {1..50}; do
		kill -0 $PID 2>/dev/null || { echo "  FAIL  the server stopped:"; cat "$TMP/log"; exit 1; }
		curl -s -o /dev/null "$URL/v1/status" && return
		sleep 0.1
	done
}
# crash: kill the server without letting it clean up
crash() { kill -9 $PID; wait $PID 2>/dev/null; }

start
source tests/lib.sh

# send TEXT OFFSET ID: send one piece and print the status code
send() { printf "$1" | code -X PATCH -H "Upload-Offset: $2" --data-binary @- "$URL/v1/uploads/$3"; }
photos() { curl -s "$URL/v1/status" | grep -oE '[0-9]+'; }
exists() { [ -e "$1" ] && echo yes || echo no; }
# gone ID: the upload's record and both possible files are removed
gone() { echo "$(code -I "$URL/v1/uploads/$1") $(exists "$DATA/partial/$1") $(exists "$DATA/incoming/$1")"; }

# A normal photo, in two pieces
ID=$(new_upload 'first photo')
want "first piece" 204 "$(send 'first' 0 "$ID")"
want "not recorded before it's complete" 0 "$(photos)"
want "last piece" 204 "$(send ' photo' 5 "$ID")"
want "the photo is recorded" 1 "$(photos)"
want "the stored file matches the original" "$(printf 'first photo' | sha)" "$(sha <"$DATA/incoming/$ID")"
want "nothing is left in partial" no "$(exists "$DATA/partial/$ID")"
want "the upload record is removed" 404 "$(code -I "$URL/v1/uploads/$ID")"
want "check no longer calls it missing" '{"missing":[]}' \
	"$(curl -s -X POST "$URL/v1/photos/check" -d "{\"sha256\": [\"$(printf 'first photo' | sha)\"]}")"

# The same photo again
ID=$(new_upload 'first photo')
want "a duplicate is accepted" 204 "$(send 'first photo' 0 "$ID")"
want "but not recorded twice" 1 "$(photos)"
want "and its record and files are removed" "404 no no" "$(gone "$ID")"

# Right size, wrong bytes
ID=$(new_upload 'good')
want "a damaged photo is refused" 422 "$(send 'baad' 0 "$ID")"
want "and not recorded" 1 "$(photos)"
want "and its record and files are removed" "404 no no" "$(gone "$ID")"

# stuck TEXT: upload everything, but make the finish step fail by hiding incoming/
stuck() {
	ID=$(new_upload "$1")
	mv "$DATA/incoming" "$DATA/hidden"
	want "$2" 500 "$(send "$1" 0 "$ID")"
	mv "$DATA/hidden" "$DATA/incoming"
}

# The finish step fails once, then the phone tries again
stuck 'second photo' "finish step fails"
want "all bytes are still counted" 12 "$(header Upload-Offset -I "$URL/v1/uploads/$ID")"
want "an empty retry finishes it" 204 "$(send '' 12 "$ID")"
want "and the photo is recorded" 2 "$(photos)"

# The server crashes with three uploads complete but not finished, and one half sent
stuck 'before the move' "crash before the move"; BEFORE=$ID
stuck 'after the move' "crash after the move"; AFTER=$ID
stuck 'broken on disk' "crash with a damaged file"; BROKEN=$ID
HALF=$(new_upload 'half sent')
want "crash halfway through a photo" 204 "$(send 'half' 0 "$HALF")"
crash
mv "$DATA/partial/$AFTER" "$DATA/incoming/$AFTER"
printf 'BROKEN' >"$DATA/partial/$BROKEN"
start

want "restart records the two good photos" 4 "$(photos)"
want "moves the one that was waiting" yes "$(exists "$DATA/incoming/$BEFORE")"
want "keeps the one already moved" yes "$(exists "$DATA/incoming/$AFTER")"
want "removes the damaged one" "404 no no" "$(gone "$BROKEN")"
want "keeps the half sent one" 4 "$(header Upload-Offset -I "$URL/v1/uploads/$HALF")"
want "which can then be completed" 204 "$(send ' sent' 4 "$HALF")"
want "and is recorded" 5 "$(photos)"

finish
