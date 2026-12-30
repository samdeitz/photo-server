# Shared helpers. The other scripts load this file; don't run it by itself.
URL=${URL:-http://127.0.0.1:8091}   # test another server with: URL=... bash tests/status.sh
DATA=${DATA:-./data}                # the server's data folder
fails=0

if ! curl -s -o /dev/null --max-time 5 "$URL/v1/status"; then
	echo "No server at $URL. Start it with: go run ."
	exit 1
fi

# want NAME EXPECTED ACTUAL: compare two values and print the result
want() {
	if [ "$2" = "$3" ]; then
		echo "  ok    $1"
	else
		echo "  FAIL  $1: wanted '$2', got '$3'"
		fails=$((fails + 1))
	fi
}

# code CURL-ARGUMENTS: make a request and print only its status code
code() { curl -s -o /dev/null --max-time 10 -w '%{http_code}' "$@"; }

# header NAME CURL-ARGUMENTS: make a request and print one response header
header() {
	local name=$1; shift
	curl -s -o /dev/null -D - --max-time 10 "$@" | tr -d '\r' | awk -F': ' -v n="$name" 'tolower($1) == tolower(n) { print $2 }'
}

# sha: print the fingerprint of whatever is piped in (Macs have shasum instead)
sha() {
	if command -v sha256sum >/dev/null; then sha256sum; else shasum -a 256; fi | cut -d' ' -f1
}

# new_upload TEXT: announce an upload holding TEXT and print its ID
new_upload() {
	curl -s --max-time 10 -X POST "$URL/v1/uploads" \
		-d "{\"sha256\": \"$(printf "$1" | sha)\", \"size\": $(printf "$1" | wc -c), \"original_name\": \"test.txt\"}" |
		grep -oE '[A-Z2-7]{26}'
}

# finish: print the total, and exit with an error if anything failed
finish() {
	if [ "$fails" -eq 0 ]; then echo "  all passed"; else echo "  $fails failed"; exit 1; fi
}
