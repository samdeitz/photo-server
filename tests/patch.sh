#!/bin/bash
# PATCH /v1/uploads/{id}
source "$(dirname "$0")/lib.sh"
echo "patch"

ID=$(new_upload 'hello\n')
# send TEXT OFFSET ID: send one piece and print the status code
send() { printf "$1" | code -X PATCH -H "Upload-Offset: $2" --data-binary @- "$URL/v1/uploads/$3"; }
offset() { header Upload-Offset "$@"; }

want "unknown ID" 404 "$(send hel 0 NOPE)"
want "no offset header" 400 "$(printf hel | code -X PATCH --data-binary @- "$URL/v1/uploads/$ID")"
want "offset isn't a number" 400 "$(send hel abc "$ID")"
want "negative offset" 400 "$(send hel -1 "$ID")"
want "starting too far ahead" 409 "$(send lo 3 "$ID")"
want "first piece" 204 "$(send hel 0 "$ID")"
want "same piece again" 409 "$(send hel 0 "$ID")"
want "second piece reports the new position" 6 "$(printf 'lo\n' | offset -X PATCH -H 'Upload-Offset: 3' --data-binary @- "$URL/v1/uploads/$ID")"

if [ -f "$DATA/partial/$ID" ]; then
	want "the rebuilt file matches the original" "$(echo hello | sha)" "$(sha <"$DATA/partial/$ID")"
else
	echo "  skip  the rebuilt file matches the original (no $DATA/partial/$ID)"
fi

BIG=$(new_upload hello)
got=$(send 'hello, this is too long' 0 "$BIG")
want "a piece larger than the photo is refused" yes "$([ "$got" -ge 400 ] && echo yes || echo "no, $got")"
if [ -f "$DATA/partial/$BIG" ]; then
	size=$(wc -c <"$DATA/partial/$BIG")
	want "and the extra bytes aren't kept on disk" yes "$([ "$size" -le 5 ] && echo yes || echo "no, file is $((size)) bytes")"
fi

finish
