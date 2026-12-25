#!/usr/bin/env bash
# Tests, cross-compiles and packs LawBot Canada into dist/.
#
#   scripts/build.sh --src OFFICIAL --bills bills.json [--version 1.0.0] [--skip-tests] [--windows-only]
#
# OFFICIAL is a checkout or zip of github.com/justicecanada/laws-lois-xml. The
# library is built from it and content/, and goes into the zip, so the app works
# at once and offline. --db FILE packs a finished library instead. bills.json is
# packed too: with it an update only asks Parliament for what changed.
set -euo pipefail
cd "$(dirname "$0")/.."

winres=github.com/tc-hib/go-winres@v0.3.3
version=1.0.0 src='' db='' bills='' tests=1 all=1
while (($#)); do
	case $1 in
	--src) src=$2; shift 2 ;;
	--db) db=$2; shift 2 ;;
	--bills) bills=$2; shift 2 ;;
	--version) version=$2; shift 2 ;;
	--skip-tests) tests=0; shift ;;
	--windows-only) all=0; shift ;;
	*) echo "unknown option: $1" >&2; exit 2 ;;
	esac
done
[[ $version =~ ^[0-9]+(\.[0-9]+){1,2}$ ]] || { echo "the version must look like 1.2.3" >&2; exit 2; }
[[ -z $src || -z $db ]] || { echo "use --src or --db, not both" >&2; exit 2; }
for f in "$src" "$db" "$bills"; do
	[[ -z $f || -s $f ]] || { echo "not found: $f" >&2; exit 2; }
done

if [[ -n $src$db && -z $bills ]]; then
	echo "note: without --bills the first update of the laws has to ask Parliament about every bill, about 20 minutes" >&2
fi

if ((tests)); then
	unformatted=$(gofmt -l *.go internal)
	[[ -z $unformatted ]] || echo "not formatted with gofmt: $unformatted" >&2
	go vet ./...
	go test ./...
fi

work=$(mktemp -d)
trap 'rm -rf "$work"; rm -f rsrc_windows_*.syso' EXIT
rm -rf dist
mkdir -p dist

if [[ -n $src ]]; then
	echo "building the library"
	db="$work/lawbot.db"
	# The commit is kept in the library, so the app knows when there is nothing new.
	if [[ -d $src ]]; then
		commit=$(git -C "$src" rev-parse HEAD 2>/dev/null || true)
	else
		commit=$(unzip -z "$src" | tail -n 1 | grep -Eo '^[0-9a-f]{40}$' || true)
	fi
	[[ -n $commit ]] || echo "note: the commit of the official files is unknown; the first update will download them again" >&2
	go run ./internal/ingest/cmd/ingest -src "$src" -out "$db" -content content -commit "$commit" ${bills:+-bills "$bills"}
fi

# Icon, version details and manifest for Windows.
cp scripts/windows/winres.json "$work/"
cp web/img/icon.png "$work/icon.png"
go run "$winres" make --in "$work/winres.json" --out rsrc --arch amd64,arm64 \
	--file-version "$version" --product-version "$version"

compile() { # os arch output [extra linker flags]
	echo "building $3"
	CGO_ENABLED=0 GOOS=$1 GOARCH=$2 go build -trimpath -ldflags "-s -w -X main.version=$version ${4:-}" -o "$3" .
}
compile windows amd64 "dist/LawBot Canada.exe" "-H windowsgui"
if ((all)); then
	compile windows arm64 "dist/LawBot Canada (ARM).exe" "-H windowsgui"
	compile darwin arm64 dist/lawbot-mac-apple
	compile darwin amd64 dist/lawbot-mac-intel
	compile linux amd64 dist/lawbot-linux
fi

folder="$work/zip/LawBot Canada"
mkdir -p "$folder"
cp "dist/LawBot Canada.exe" scripts/windows/README.txt "$folder/"
if [[ -n $db ]]; then cp "$db" "$folder/lawbot.db"; fi
if [[ -n $bills ]]; then cp "$bills" "$folder/bills.json"; fi
echo "packing"
out="$PWD/dist/LawBot-Canada-$version-windows.zip"
if command -v zip >/dev/null; then
	(cd "$work/zip" && zip -q -r -9 "$out" "LawBot Canada")
else
	python3 -I - "$work/zip" "$out" <<'PY'
import os, sys, zipfile
root, out = sys.argv[1:]
with zipfile.ZipFile(out, "w", zipfile.ZIP_DEFLATED, compresslevel=9) as z:
    for folder, _, names in os.walk(root):
        for n in sorted(names):
            p = os.path.join(folder, n)
            z.write(p, os.path.relpath(p, root))
PY
fi
(cd dist && sha256sum -- * >SHA256SUMS.txt)
ls -lh dist
