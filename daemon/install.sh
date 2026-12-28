#!/bin/sh
set -eu

cd "$(dirname "$0")"
work=$(mktemp -d "${TMPDIR:-/tmp}/headcount.XXXXXXXX")
trap 'rm -rf "$work"' EXIT
export TMPDIR="$work"
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o "$work/headcountd" .
sudo install -Dm755 "$work/headcountd" /usr/local/bin/headcountd
sudo install -Dm644 headcountd.service /etc/systemd/system/headcountd.service
sudo systemctl daemon-reload
sudo systemctl enable headcountd.service
sudo systemctl restart headcountd.service
