#!/bin/sh
# Builds the browser version of Celestine, uploads the assets (with brotli-compressed wasm) to the celestine-web
# R2 bucket, and deploys the celestine-web Worker at app.celestine.halid.dev.
#
#   ./deploy.sh                                build, upload assets, and deploy Worker
#   SKIP_BUILD=1 ./deploy.sh                   upload existing dist/web and deploy Worker
#   SKIP_BUILD=1 SKIP_UPLOAD=1 ./deploy.sh     deploy Worker only
set -eu
DOMAIN=${CELESTINE_WEB_DOMAIN:-app.celestine.halid.dev}
BUCKET=celestine-web
here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/../.." && pwd)

if [ "${SKIP_BUILD:-0}" != "1" ]; then
	"$root/scripts/web.sh" build
fi

if [ "${SKIP_UPLOAD:-0}" != "1" ]; then
	WASM=$(ls -t "$root"/dist/web/*.wasm | head -1)
	WASM_NAME=$(basename "$WASM")

	# Ensure the R2 bucket exists (idempotent).
	if ! cf r2 buckets list 2>/dev/null | grep -q "\"$BUCKET\""; then
		cf r2 buckets create --name "$BUCKET"
	fi

	# Pre-compress the wasm with brotli so browsers download ~9 MB instead of ~44 MB.
	BR_TMP=$(mktemp -d)
	trap 'rm -rf "$BR_TMP"' EXIT
	if command -v brotli >/dev/null 2>&1; then
		echo "Compressing $WASM_NAME with brotli..."
		brotli -6 -c "$WASM" > "$BR_TMP/$WASM_NAME.br"
	fi

	put() {
		key=$1
		file=$2
		mime=$3
		echo "Uploading $key ($(du -h "$file" | cut -f1))..."
		cf r2 objects put "$key" --bucket-name "$BUCKET" --file "$file" --content-type "$mime" >/dev/null
	}

	# The build the live index.html names now: kept after this deploy, for a tab that is still loading it (#683).
	PREV=$(cf r2 objects get index.html --bucket-name "$BUCKET" --text 2>/dev/null | grep -o 'celestine\.[0-9a-f]*\.wasm' | head -1 || true)

	# Upload immutable/static assets first, then index.html and sw.js last so live visitors never see a half-updated build.
	if [ -f "$BR_TMP/$WASM_NAME.br" ]; then
		put "$WASM_NAME.br" "$BR_TMP/$WASM_NAME.br" "application/wasm"
	fi
	put "$WASM_NAME" "$WASM" "application/wasm"
	put "wasm_exec.js" "$root/dist/web/wasm_exec.js" "text/javascript; charset=utf-8"
	put "touch.js" "$root/dist/web/touch.js" "text/javascript; charset=utf-8"
	put "icon-256.png" "$root/dist/web/icon-256.png" "image/png"
	put "icon-512.png" "$root/dist/web/icon-512.png" "image/png"
	put "manifest.webmanifest" "$root/dist/web/manifest.webmanifest" "application/manifest+json"
	put "sw.js" "$root/dist/web/sw.js" "text/javascript; charset=utf-8"
	put "index.html" "$root/dist/web/index.html" "text/html; charset=utf-8"

	# Each deploy is a new hashed wasm and its brotli copy, about 56 MB: the ones of older deploys than the last are
	# deleted, as no page names them any more (#683).
	cf r2 objects list --bucket-name "$BUCKET" --per-page 1000 2>/dev/null |
		grep -o '"key": *"celestine\.[0-9a-f]*\.wasm\(\.br\)\?"' | sed 's/.*"\(celestine[^"]*\)"/\1/' |
		while read -r key; do
			case "${key%.br}" in "$WASM_NAME" | "$PREV") continue ;; esac
			echo "Deleting old build $key..."
			cf r2 objects delete "$key" --bucket-name "$BUCKET" --force >/dev/null || echo "could not delete $key"
		done
fi

# Deploy Worker via `cf deploy --prebuilt`, matching cloudflare/update/deploy.sh.
out=$(mktemp -d)
w=$out/.cloudflare/output/v0/workers/default
mkdir -p "$w/bundle"
cp "$here/worker.js" "$w/bundle/"
echo '{"buildContext":{"isPreview":false,"mode":"production"}}' > "$out/.cloudflare/output/v0/config.json"
cat > "$w/worker.config.json" <<EOF
{
  "name": "celestine-web", "compatibilityDate": "2026-01-01", "workersDev": false,
  "domains": ["$DOMAIN"],
  "manifest": { "type": "complete", "mainModule": "worker.js", "modules": { "worker.js": { "type": "esm" } } },
  "env": { "WEB": { "type": "r2", "name": "$BUCKET" } }
}
EOF
(cd "$out" && cf deploy --prebuilt)
rm -rf "$out"
echo "Live at https://$DOMAIN/"
