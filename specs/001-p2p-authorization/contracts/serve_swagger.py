#!/usr/bin/env python3
"""Show the proposed APIs of p2p-d and p2p-m on this machine, and through Tailscale in the tailnet.

    python3 serve_swagger.py [--port PORT]
    tailscale serve --https=8445 http://127.0.0.1:8066

- The script listens only on this machine.
- The second command opens the page in the tailnet, under the HTTPS name of this machine.
  - Safari refuses the page without HTTPS.
  - Do not use "tailscale funnel", because it opens the page to the internet.
- The script serves only the two (2) files next to it, and changes nothing.
- The page cannot send requests to p2p.
"""

from __future__ import annotations

import argparse
import gzip
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from urllib.parse import urlsplit

HERE = Path(__file__).resolve().parent
APIS = {"p2p-d": "decisions", "p2p-m": "management"}
FILES = {f"/{name}.openapi.yml": HERE / f"{name}.openapi.yml" for name in APIS}

VIEWER = "https://unpkg.com/swagger-ui-dist@5.17.14"
CSS_SHA = "sha384-wxLW6kwyHktdDGr6Pv1zgm/VGJh99lfUbzSn6HNHBENZlCN7W602k9VkGdxuFvPn"
JS_SHA = "sha384-wmyclcVGX/WhUkdkATwhaK1X1JtiNrr2EoYJ+diV3vj4v6OC5yCeSu+yW13SYJep"
POLICY = (
    "default-src 'none'; connect-src 'self'; img-src 'self' data:; font-src data:; "
    "script-src https://unpkg.com 'unsafe-inline'; style-src https://unpkg.com 'unsafe-inline'"
)

PAGE = """<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>@NAME@ API (proposed)</title>
  <link rel="stylesheet" href="@VIEWER@/swagger-ui.css" integrity="@CSS_SHA@" crossorigin="anonymous">
  <style>
    body { margin: 0; }
    header { background: #fff4ce; color: #3b2f00; font: 14px sans-serif;
             padding: 8px 16px; display: flex; flex-wrap: wrap; gap: 4px 16px; align-items: baseline; }
    header a { color: inherit; }
    header a[aria-current] { font-weight: bold; text-decoration: none; }
    .swagger-ui .opblock-tag { flex-wrap: wrap; }
    .swagger-ui .opblock-tag > a { flex: 1; }
    .swagger-ui .opblock-tag > small { order: 1; flex: 1 0 100%; padding: 0; }
    .swagger-ui table { display: block; overflow-x: auto; }
    .swagger-ui .response-col_links { display: none; }
    .swagger-ui .opblock-description .renderedMarkdown li { line-height: 1.7; }
    .swagger-ui .opblock-description .renderedMarkdown li code { font-size: 12px; padding: 1px 5px; }
    .swagger-ui .renderedMarkdown td, .swagger-ui .renderedMarkdown th { padding: 4px 12px 4px 0; vertical-align: top; text-align: left; }
    .swagger-ui table.model .renderedMarkdown table tr > *:is(td, th) { padding: 4px 12px 4px 0; width: auto; font-weight: normal; }
    .swagger-ui table.model .renderedMarkdown table code { font-size: 12px; padding: 1px 4px; }
    .swagger-ui .renderedMarkdown pre code { color: #3b4151; font-size: 12px; font-weight: 400; }
    @media (max-width: 640px) {
      .swagger-ui .opblock-section-request-body .table-container { padding: 0; }
      .swagger-ui .opblock-section-request-body .table-container :is(tbody, tr, td) { display: block; width: auto; max-width: none; }
      .swagger-ui .opblock-section-request-body .table-container tr { padding: 10px 0; border-bottom: 1px solid #ccc; }
      .swagger-ui .opblock-section-request-body .table-container td { padding: 0 0 4px; }
      .swagger-ui table.headers thead { display: none; }
      .swagger-ui table.headers :is(tbody, tr, td) { display: block; width: auto; padding: 0 0 2px; }
      .swagger-ui section.models .model-container { margin: 0 0 12px; }
      .swagger-ui table.model > tbody > tr.description > td { display: block; width: auto; padding: 0 0 4px; }
      .swagger-ui table.model .renderedMarkdown table tr { display: block; padding: 6px 0; border-bottom: 1px solid #ccc; }
      .swagger-ui table.model .renderedMarkdown table tr > *:is(td, th) { display: inline; padding: 0 6px 0 0; border: 0; }
      .swagger-ui table.model .renderedMarkdown table tr > td:is(:last-child, :nth-child(n + 3)) { display: block; padding-top: 3px; }
    }
  </style>
</head>
<body>
  <header>@LINKS@ <span>Proposed. Nobody has built this yet.</span> <a href="/@NAME@.openapi.yml">File</a></header>
  <div id="swagger-ui"></div>
  <script src="@VIEWER@/swagger-ui-bundle.js" integrity="@JS_SHA@" crossorigin="anonymous"></script>
  <script>
    SwaggerUIBundle({
      url: "/@NAME@.openapi.yml",
      dom_id: "#swagger-ui",
      deepLinking: true,
      docExpansion: "list",
      defaultModelsExpandDepth: 0,
      supportedSubmitMethods: []
    });
  </script>
</body>
</html>
"""


def page(name: str) -> bytes:
    links = " ".join(
        f'<a href="/{api}"{" aria-current=page" if api == name else ""}>{api}, {what}</a>' for api, what in APIS.items()
    )
    text = PAGE
    for key, value in {"LINKS": links, "NAME": name, "VIEWER": VIEWER, "CSS_SHA": CSS_SHA, "JS_SHA": JS_SHA}.items():
        text = text.replace(f"@{key}@", value)
    return text.encode()


class Handler(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    def do_HEAD(self) -> None:  # noqa: N802
        self.respond(send_body=False)

    def do_GET(self) -> None:  # noqa: N802
        self.respond(send_body=True)

    def respond(self, *, send_body: bool) -> None:
        path = urlsplit(self.path).path
        name = path.strip("/") or next(iter(APIS))
        if name in APIS:
            status, kind, body = 200, "text/html; charset=utf-8", page(name)
        elif path in FILES:
            status, kind, body = 200, "text/plain; charset=utf-8", FILES[path].read_bytes()
        else:
            status, kind, body = 404, "text/plain; charset=utf-8", b"not found\n"
        zipped = "gzip" in self.headers.get("Accept-Encoding", "")
        if zipped:
            body = gzip.compress(body, compresslevel=5)
        self.send_response(status)
        self.send_header("Content-Type", kind)
        self.send_header("Cache-Control", "no-cache")
        self.send_header("Content-Security-Policy", POLICY)
        self.send_header("Referrer-Policy", "no-referrer")
        self.send_header("X-Content-Type-Options", "nosniff")
        self.send_header("Content-Length", str(len(body)))
        if zipped:
            self.send_header("Content-Encoding", "gzip")
        self.end_headers()
        if send_body:
            self.wfile.write(body)


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--port", type=int, default=8066)
    args = parser.parse_args()
    server = ThreadingHTTPServer(("127.0.0.1", args.port), Handler)
    print(f"http://127.0.0.1:{args.port}/", flush=True)
    try:
        server.serve_forever()
    except KeyboardInterrupt:
        pass
    finally:
        server.server_close()


if __name__ == "__main__":
    main()
