#!/usr/bin/env python3
"""Receive files POSTed from a logged-in Confluence tab and save them to one directory.

Use it to export page sources, rendered text or attachment bytes that exceed the browser
evaluate result limit. The tab sends `fetch("http://127.0.0.1:<port>/<name>", {method: "POST",
body, targetAddressSpace: "local"})`. Names are reduced to [A-Za-z0-9._-]. Stop it when done.
"""

import argparse
import http.server
import os
import re


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("directory", help="Existing directory that receives the files")
    parser.add_argument("--origin", required=True, help="Allowed origin, e.g. https://example.atlassian.net")
    parser.add_argument("--port", type=int, default=18933)
    args = parser.parse_args()

    class Handler(http.server.BaseHTTPRequestHandler):
        def cors(self) -> None:
            self.send_header("Access-Control-Allow-Origin", args.origin)
            self.send_header("Access-Control-Allow-Private-Network", "true")
            self.send_header("Access-Control-Allow-Headers", "*")
            self.send_header("Access-Control-Allow-Methods", "POST")

        def do_OPTIONS(self) -> None:  # noqa: N802 - http.server naming
            self.send_response(204)
            self.cors()
            self.end_headers()

        def do_POST(self) -> None:  # noqa: N802 - http.server naming
            if self.headers.get("Origin") != args.origin:
                self.send_response(403)
                self.end_headers()
                return
            name = re.sub(r"[^A-Za-z0-9._-]", "", self.path.strip("/"))
            if not name or name.startswith("."):
                self.send_response(400)
                self.cors()
                self.end_headers()
                return
            length = int(self.headers.get("Content-Length", "0"))
            with open(os.path.join(args.directory, name), "wb") as out:
                out.write(self.rfile.read(length))
            self.send_response(200)
            self.cors()
            self.end_headers()
            self.wfile.write(b"ok")

        def log_message(self, *_: object) -> None:
            pass

    server = http.server.HTTPServer(("127.0.0.1", args.port), Handler)
    print(f"Receiving into {args.directory} on http://127.0.0.1:{args.port} for {args.origin}", flush=True)
    server.serve_forever()


if __name__ == "__main__":
    main()
