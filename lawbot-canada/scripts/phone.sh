#!/usr/bin/env bash
# Builds the phone version into dist-phone/: plain files that any web host can
# serve, with no server program.
#
#   scripts/phone.sh --db lawbot.db --npm DIR [--version 1.0.0]
#
# DIR holds node_modules with @sqlite.org/sqlite-wasm and fflate.
set -euo pipefail
cd "$(dirname "$0")/.."
version=1.0.0 db='' npm=''
while (($#)); do
	case $1 in
	--db) db=$2; shift 2 ;;
	--npm) npm=$2; shift 2 ;;
	--version) version=$2; shift 2 ;;
	*) echo "unknown option: $1" >&2; exit 2 ;;
	esac
done
[[ -s $db && -d $npm/node_modules ]] || { echo "needs --db FILE and --npm DIR" >&2; exit 2; }
out=dist-phone
rm -rf "$out"
cp -r web "$out"
cp phone/web/js/*.js "$out/js/"
cp phone/web/phone.css "$out/css/phone.css"
rm -f "$out/img/preview.png" "$out/app.webmanifest" "$out"/fonts/*.txt
sq=$npm/node_modules/@sqlite.org/sqlite-wasm/dist
cp "$sq"/sqlite3-bundler-friendly-*.mjs "$out/js/sqlite3.mjs"
cp "$npm/node_modules/fflate/esm/browser.js" "$out/js/fflate.mjs"
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" "$out/js/"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
GOOS=js GOARCH=wasm go build -modfile=phone/go.phone.mod -trimpath -ldflags "-s -w -X main.version=$version" -o "$work/engine.wasm" ./phone
python3 phone/pack.py "$db" "$out" "$work/engine.wasm" "$sq/sqlite3.wasm"
node phone/first.js "$out"
du -sh "$out"
