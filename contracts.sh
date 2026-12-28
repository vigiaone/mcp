#!/bin/sh
# Brings the modules' contracts to testdata/contracts. Then: go test ./... says what changed.
set -eu
cd "$(dirname "$0")/testdata/contracts"
for m in centraliza monitora rastreia atualiza registra fareja inspeciona valida atende; do
  curl -fsS -m 30 -o "$m.new" "https://gitlab.gutocarvalho.net/open/vigia/$m/-/raw/main/openapi.yaml"
  mv "$m.new" "$m.yaml"
done
