#!/bin/bash
# GET /v1/status
source "$(dirname "$0")/lib.sh"
echo "status"

want "answers 200" 200 "$(code "$URL/v1/status")"
want "says it is JSON" application/json "$(header Content-Type "$URL/v1/status")"
want "reports a photo count" 1 "$(curl -s "$URL/v1/status" | grep -cE '"photos": ?[0-9]+')"
want "refuses POST" 405 "$(code -X POST "$URL/v1/status")"

finish
