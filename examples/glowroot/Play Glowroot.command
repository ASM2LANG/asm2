#!/bin/zsh
set -e
cd "$(dirname "$0")/../.."
export PATH="/opt/homebrew/bin:/usr/local/go/bin:/usr/local/bin:$PATH"
exec go run . run examples/glowroot
