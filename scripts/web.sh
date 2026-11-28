#!/bin/sh
# Builds the browser version into dist/web (index.html, the wasm, wasm_exec.js, and what makes it an app that
# can be installed and opens offline: manifest, service worker, icons) and serves it on :8765.
#   scripts/web.sh          build and serve
#   scripts/web.sh build    build only
#   scripts/web.sh serve    serve existing build on :8765
# The library lives in the browser's IndexedDB (store_js.go); see docs/18-web.md.
set -eu
cd "$(dirname "$0")/.."

if [ "${1:-}" != serve ]; then
	# Remove stale hashed wasm files so the service worker always caches the freshly built binary.
	rm -f dist/web/*.wasm
	# in a workspace (go.work, a local Ryugo) the modules are the workspace's; alone, the tool's are taken in
	if [ -f go.work ]; then
		go run github.com/egoist/mygo/cmd/mygo build -platform web
	else
		GOFLAGS=-mod=mod go run github.com/egoist/mygo/cmd/mygo build -platform web
	fi
	cp web/manifest.webmanifest web/sw.js web/touch.js web/icon-256.png web/icon-512.png dist/web/
	WASM=$(ls -t dist/web/*.wasm | head -1 | xargs basename)
	# the page says it is an app, and registers the worker; the cache is named for the wasm, so a new build is a new cache
	python3 - "$WASM" <<'PY'
import sys
w = sys.argv[1]
p = 'dist/web/index.html'
s = open(p).read()
if 'manifest.webmanifest' not in s:
    s = s.replace(
        '</head>',
        '<link rel="manifest" href="manifest.webmanifest">'
        '<link rel="icon" href="icon-256.png">'
        '<meta name="theme-color" content="#17171a">'
        '<meta name="mobile-web-app-capable" content="yes">\n</head>',
        1,
    )
    # touch: a finger scrolls, a tap clicks, a long press is a right click (web/touch.js); before the app, so it is first
    s = s.replace('<script src="wasm_exec.js"></script>', '<script src="touch.js"></script>\n    <script src="wasm_exec.js"></script>', 1)
    # a phone does not zoom the page: the app is laid out for its width
    s = s.replace('content="width=device-width, initial-scale=1"', 'content="width=device-width, initial-scale=1, maximum-scale=1, user-scalable=no, viewport-fit=cover"', 1)
    s = s.replace('</body>', '<script>if("serviceWorker"in navigator&&location.protocol!=="file:"){navigator.serviceWorker.register("sw.js?v=' + w + '").catch(function(){})}</script>\n</body>', 1)
    open(p, 'w').write(s)
PY
fi

[ "${1:-}" = build ] && exit 0
PORT=${PORT:-8765}
echo "http://localhost:${PORT}/"
exec python3 - "$PORT" <<'PY'
import functools, http.server, os, socketserver, sys

port = int(sys.argv[1])
root = os.path.abspath('dist/web')

class Handler(http.server.SimpleHTTPRequestHandler):
    extensions_map = {
        **http.server.SimpleHTTPRequestHandler.extensions_map,
        '.wasm': 'application/wasm',
        '.webmanifest': 'application/manifest+json',
        '.js': 'text/javascript; charset=utf-8',
    }
    def translate_path(self, path):
        self.directory = root
        return super().translate_path(path)
    def end_headers(self):
        p = self.path.split('?', 1)[0]
        if p.endswith('.wasm'):
            self.send_header('Cache-Control', 'public, max-age=31536000, immutable')
        elif p in ('/', '/index.html', '/sw.js'):
            self.send_header('Cache-Control', 'no-cache')
        super().end_headers()

class Server(socketserver.ThreadingMixIn, http.server.HTTPServer):
    allow_reuse_address = True
    daemon_threads = True

Server(('127.0.0.1', port), Handler).serve_forever()
PY
