#!/usr/bin/env python3
"""Serve one directory on localhost so a logged-in Confluence tab can fetch its files.

Allows CORS and Chrome Private Network Access for a single origin. Refuses directory listings,
dotfiles and symlinks that leave the directory. Stop it after the upload.
"""

import argparse
import functools
import http.server
import os


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("directory", help="Directory holding only the files to upload")
    parser.add_argument(
        "--origin",
        required=True,
        help="Allowed origin, e.g. https://example.atlassian.net",
    )
    parser.add_argument("--port", type=int, default=18931)
    args = parser.parse_args()
    hosts = {f"127.0.0.1:{args.port}", f"localhost:{args.port}"}
    root = os.path.realpath(args.directory)

    class Handler(http.server.SimpleHTTPRequestHandler):
        def parse_request(self) -> bool:
            if not super().parse_request():
                return False
            # A DNS-rebinding page reaches 127.0.0.1 under its own host name.
            if self.headers.get("Host") not in hosts:
                self.send_error(403)
                return False
            return True

        def send_head(self):
            path = self.translate_path(self.path)
            real = os.path.realpath(path)
            # Check the requested and the resolved name; a path outside root starts with "..".
            parts = [
                part
                for target, base in ((path, args.directory), (real, root))
                for part in os.path.relpath(target, base).split(os.sep)
            ]
            if os.path.isdir(real) or any(part.startswith(".") for part in parts):
                self.send_error(404)
                return None
            return super().send_head()

        def end_headers(self) -> None:
            self.send_header("Access-Control-Allow-Origin", args.origin)
            self.send_header("Access-Control-Allow-Private-Network", "true")
            self.send_header("Access-Control-Allow-Headers", "*")
            super().end_headers()

        def do_OPTIONS(self) -> None:  # noqa: N802 - http.server naming
            self.send_response(204)
            self.end_headers()

    handler = functools.partial(Handler, directory=args.directory)
    server = http.server.HTTPServer(("127.0.0.1", args.port), handler)
    print(
        f"Serving {args.directory} on http://127.0.0.1:{args.port} for {args.origin}",
        flush=True,
    )
    server.serve_forever()


if __name__ == "__main__":
    main()
