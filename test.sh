#!/bin/bash
URL=http://127.0.0.1:8091/v1/uploads
HASH=$(echo hello | sha256sum | cut -d' ' -f1)

ID=$(curl -s -X POST $URL -d "{\"sha256\": \"$HASH\", \"size\": 6, \"original_name\": \"hello.txt\"}" | grep -oE '[A-Z2-7]{26}')
echo "upload ID: $ID"

send() { # send TEXT OFFSET
  printf "$1" | curl -s -o /dev/null -w '%{http_code}\n' -X PATCH -H "Upload-Offset: $2" --data-binary @- $URL/$ID
}

echo "first piece, want 204:"
send 'hel' 0
echo "same again, want 409:"
send 'hel' 0
echo "second piece, want 204:"
send 'lo\n' 3

echo "these two should match:"
sha256sum <data/partial/$ID
echo hello | sha256sum
