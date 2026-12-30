#!/bin/bash
# POST /v1/photos/check
source "$(dirname "$0")/lib.sh"
echo "check"

A=$(echo "test photo A $RANDOM$RANDOM" | sha)
B=$(echo "test photo B $RANDOM$RANDOM" | sha)
check() { curl -s --max-time 10 -X POST "$URL/v1/photos/check" -d "$1"; }
check_code() { code -X POST "$URL/v1/photos/check" -d "$1"; }

want "unknown photos are missing" "{\"missing\":[\"$A\",\"$B\"]}" "$(check "{\"sha256\": [\"$A\", \"$B\"]}")"
want "empty list gives an empty list" '{"missing":[]}' "$(check '{"sha256": []}')"
want "broken JSON" 400 "$(check_code '{oops')"
want "fingerprint too short" 400 "$(check_code '{"sha256": ["abc"]}')"
want "capital letters" 400 "$(check_code "{\"sha256\": [\"$(echo "$A" | tr a-f A-F | sed 's/^./A/')\"]}")"

# Build lists of 500 and 501 copies of one fingerprint
list() { local s="\"$A\""; for ((i = 1; i < $1; i++)); do s+=",\"$A\""; done; echo "{\"sha256\": [$s]}"; }
want "500 fingerprints are allowed" 200 "$(check_code "$(list 500)")"
want "501 are refused" 400 "$(check_code "$(list 501)")"

# Add a fake photo straight to the database, to prove it stops being missing
DB=$DATA/db/photos.db
if command -v sqlite3 >/dev/null && [ -f "$DB" ]; then
	trap 'sqlite3 "$DB" "DELETE FROM photos WHERE sha256 = '"'$A'"';"' EXIT   # tidy up when the script ends
	sqlite3 "$DB" "INSERT INTO photos (sha256, path, size, original_name, added_at) VALUES ('$A', 'test-$A', 1, 'test.jpg', 0);"
	want "a stored photo is not missing" "{\"missing\":[\"$B\"]}" "$(check "{\"sha256\": [\"$A\", \"$B\"]}")"
else
	echo "  skip  a stored photo is not missing (needs sqlite3 and $DB)"
fi

finish
