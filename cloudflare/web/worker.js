// The web version of Celestine: a Cloudflare Worker over an R2 bucket (celestine-web), served at app.celestine.halid.dev.
//
//   GET /                 index.html (network-first via Cache-Control: no-cache)
//   GET /<file>           the built web bundle: hashed *.wasm (pre-compressed brotli when supported), wasm_exec.js,
//                         touch.js, sw.js, manifest.webmanifest, icons
//
// Deployed by cloudflare/web/deploy.sh: builds dist/web via scripts/web.sh build, compresses *.wasm with brotli,
// uploads all assets to the celestine-web R2 bucket, and deploys this Worker.

const MIME = {
  ".html": "text/html; charset=utf-8",
  ".js": "text/javascript; charset=utf-8",
  ".wasm": "application/wasm",
  ".webmanifest": "application/manifest+json",
  ".png": "image/png",
  ".svg": "image/svg+xml",
  ".json": "application/json",
};

const CSP = [
  "default-src 'self'",
  "script-src 'self' 'unsafe-inline' 'unsafe-eval' 'wasm-unsafe-eval' blob: https://static.cloudflareinsights.com",
  "style-src 'self' 'unsafe-inline'",
  "img-src 'self' data: blob: https:",
  "media-src 'self' data: blob: https:",
  "connect-src 'self' https: blob: data:",
  "worker-src 'self' blob:",
  "frame-ancestors 'none'",
  "base-uri 'self'",
].join("; ");

function mimeOf(key) {
  const dot = key.lastIndexOf(".");
  return dot >= 0 ? MIME[key.slice(dot)] || "application/octet-stream" : "application/octet-stream";
}

function cacheControl(key) {
  if (key.endsWith(".wasm")) return "public, max-age=31536000, immutable";
  if (key === "index.html" || key === "sw.js" || key === "manifest.webmanifest") return "no-cache";
  return "public, max-age=3600";
}

export default {
  async fetch(request, env) {
    if (request.method !== "GET" && request.method !== "HEAD") {
      return new Response("method not allowed", { status: 405 });
    }
    const url = new URL(request.url);
    let key = url.pathname.replace(/^\/+/, "");
    if (key === "") key = "index.html";
    if (!/^[A-Za-z0-9._-]+$/.test(key) || key.includes("..")) {
      return new Response("not found", { status: 404 });
    }

    const accept = request.headers.get("accept-encoding") || "";
    const wantBr = key.endsWith(".wasm") && /\bbr\b/i.test(accept);

    let obj = null;
    let encodedBr = false;
    if (wantBr) {
      obj = await env.WEB.get(key + ".br");
      if (obj) encodedBr = true;
    }
    if (!obj) {
      obj = await env.WEB.get(key);
    }
    if (!obj) {
      return new Response("not found", { status: 404 });
    }

    const etag = encodedBr ? `"br-${obj.etag}"` : obj.httpEtag;
    const inm = request.headers.get("if-none-match");
    const headers = new Headers();
    headers.set("content-type", mimeOf(key));
    headers.set("etag", etag);
    headers.set("cache-control", cacheControl(key));
    headers.set("x-content-type-options", "nosniff");
    headers.set("referrer-policy", "no-referrer");
    headers.set("x-frame-options", "DENY");
    headers.set("strict-transport-security", "max-age=31536000");
    if (key.endsWith(".wasm")) {
      headers.set("vary", "Accept-Encoding");
    }
    if (key === "index.html") {
      headers.set("content-security-policy", CSP);
    }
    if (encodedBr) {
      headers.set("content-encoding", "br");
    }

    if (inm && inm === etag) {
      return new Response(null, { status: 304, headers });
    }
    if (request.method === "HEAD") {
      headers.set("content-length", String(obj.size));
      return new Response(null, { status: 200, headers });
    }
    const init = { status: 200, headers };
    if (encodedBr) {
      init.encodeBody = "manual";
    }
    return new Response(obj.body, init);
  },
};
