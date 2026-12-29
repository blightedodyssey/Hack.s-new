#!/usr/bin/env bash
# What the image of a codespace lacks. The tests need none of it. It is for
# trying the window there: PATH=~/stand-ins:$PATH go run ./cmd/borderline
set -euo pipefail
# One program plays all six tools. It goes by the name it is called with, and
# needs no account.
mkdir -p ~/stand-ins
go build -o ~/stand-ins/claude ./tools/fake
for name in codex agy opencode pi hermes; do ln -sf claude ~/stand-ins/$name; done
sudo apt-get update -qq
sudo apt-get install -y -qq tmux
