"""A stand-in AIdome that serves the contract example to one fake key."""

import http.server
import pathlib
import sys

# Arguments: port, then optionally the address to bind and the example file.
HOST = sys.argv[2] if len(sys.argv) > 2 else "127.0.0.1"


def example():
    if len(sys.argv) > 3:
        return pathlib.Path(sys.argv[3])
    return pathlib.Path(__file__).resolve().parents[2] / "internal/testdata/v1.example.json"


class Handler(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        ok = (
            self.path == "/api/v1/telemetry/metrics"
            and self.headers.get("Authorization") == "Bearer install-test-key"
        )
        body = example().read_bytes() if ok else b""
        self.send_response(200 if ok else 401)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)


http.server.ThreadingHTTPServer((HOST, int(sys.argv[1])), Handler).serve_forever()
