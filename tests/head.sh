#!/bin/bash
# HEAD /v1/uploads/{id}
source "$(dirname "$0")/lib.sh"
echo "head"

ID=$(new_upload 'hello\n')
at="$URL/v1/uploads/$ID"

want "unknown ID" 404 "$(code -I "$URL/v1/uploads/NOPE")"
want "a real upload" 200 "$(code -I "$at")"
want "starts at 0" 0 "$(header Upload-Offset -I "$at")"
want "gives the total size" 6 "$(header Upload-Length -I "$at")"
printf hel | code -X PATCH -H 'Upload-Offset: 0' --data-binary @- "$at" >/dev/null
want "moves on after a piece" 3 "$(header Upload-Offset -I "$at")"

finish
