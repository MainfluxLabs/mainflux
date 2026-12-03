# Copyright (c) Mainflux
# SPDX-License-Identifier: Apache-2.0

import json
import random
from http.server import BaseHTTPRequestHandler, HTTPServer


class Handler(BaseHTTPRequestHandler):
    def do_GET(self):
        self.respond()

    def do_POST(self):
        length = int(self.headers.get("Content-Length", 0))
        print(f"Received {self.rfile.read(length).decode()}", flush=True)
        self.respond()

    def respond(self):
        body = json.dumps({
            "temperature": round(random.uniform(15, 35), 2),
            "humidity": random.randint(30, 89),
            "pressure": random.randint(980, 1039),
            "co2": random.randint(400, 1599),
            "voltage": round(random.uniform(3, 4), 3),
            "current": round(random.uniform(0, 2), 3),
            "battery": random.randint(0, 99),
            "rssi": random.randint(-99, -40),
            "status": "ok",
        }).encode()
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)


HTTPServer(("0.0.0.0", 8080), Handler).serve_forever()
