#!/usr/bin/env python3
"""Receive files POSTed from a logged-in Confluence tab and save them to one directory.

Use it to export page sources, rendered text or attachment bytes that exceed the browser
evaluate result limit. The tab sends `fetch("http://127.0.0.1:<port>/<name>", {method: "POST",
body, targetAddressSpace: "local"})`. Names are reduced to [A-Za-z0-9._-]. Existing files are never
overwritten, and one file is at most 50 MB. Stop it when done.
"""

import argparse
import http.server
import os
import re

MAX_BYTES = 50 * 1024 * 1024


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("directory", help="Existing directory that receives the files")
    parser.add_argument(
        "--origin",
        required=True,
        help="Allowed origin, e.g. https://example.atlassian.net",
    )
    parser.add_argument("--port", type=int, default=18933)
    args = parser.parse_args()
    hosts = {f"127.0.0.1:{args.port}", f"localhost:{args.port}"}

    class Handler(http.server.BaseHTTPRequestHandler):
        def parse_request(self) -> bool:
            if not super().parse_request():
                return False
            # A DNS-rebinding page reaches 127.0.0.1 under its own host name.
            if self.headers.get("Host") not in hosts:
                self.send_error(403)
                return False
            return True

        def cors(self) -> None:
            self.send_header("Access-Control-Allow-Origin", args.origin)
            self.send_header("Access-Control-Allow-Private-Network", "true")
            self.send_header("Access-Control-Allow-Headers", "*")
            self.send_header("Access-Control-Allow-Methods", "POST")

        def reply(self, status: int) -> None:
            self.send_response(status)
            self.cors()
            self.end_headers()

        def do_OPTIONS(self) -> None:  # noqa: N802 - http.server naming
            self.reply(204)

        def do_POST(self) -> None:  # noqa: N802 - http.server naming
            if self.headers.get("Origin") != args.origin:
                self.send_response(403)
                self.end_headers()
                return
            name = re.sub(r"[^A-Za-z0-9._-]", "", self.path.strip("/"))
            if not name or name.startswith("."):
                self.reply(400)
                return
            header = self.headers.get("Content-Length", "")
            if not header.isdecimal():
                self.reply(400)
                return
            length = int(header)
            if length > MAX_BYTES:
                self.reply(413)
                return
            data = self.rfile.read(length)
            if len(data) != length:
                self.reply(400)
                return
            flags = os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW
            try:
                fd = os.open(os.path.join(args.directory, name), flags, 0o644)
            except FileExistsError:
                self.reply(409)
                return
            with os.fdopen(fd, "wb") as out:
                out.write(data)
            self.reply(200)
            self.wfile.write(b"ok")

        def log_message(self, *_: object) -> None:
            pass

    server = http.server.HTTPServer(("127.0.0.1", args.port), Handler)
    print(
        f"Receiving into {args.directory} on http://127.0.0.1:{args.port} for {args.origin}",
        flush=True,
    )
    server.serve_forever()


if __name__ == "__main__":
    main()
