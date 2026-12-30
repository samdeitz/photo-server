#!/bin/bash
# Build on this PC, install on stark, restart, and check that it answers
set -e
cd "$(dirname "$0")"

HOST=${HOST:-sam@stark}
BIN=/usr/local/bin/photo-server

echo "Building..."
go vet .
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /tmp/photo-server .

echo "Copying..."
scp /tmp/photo-server "$HOST:/tmp/photo-server"

echo "Installing..."
ssh -t "$HOST" "
	set -e
	sudo cp $BIN $BIN.old
	sudo install -o root -g root -m 755 /tmp/photo-server $BIN
	sudo systemctl restart photo-server
	curl -fsS --retry 10 --retry-delay 1 --retry-connrefused http://127.0.0.1:8090/v1/status
"

echo "Deployed"
