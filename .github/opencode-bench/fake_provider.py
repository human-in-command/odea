"""Fake OpenAI-compatible provider: answers every chat completion with 'pong'."""

import json
import sys
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

USAGE = {"prompt_tokens": 5, "completion_tokens": 1, "total_tokens": 6}


class Handler(BaseHTTPRequestHandler):
    def log_message(self, fmt, *args):
        sys.stderr.write("fake: " + fmt % args + "\n")

    def reply(self, kind, payload):
        self.send_response(200)
        self.send_header("Content-Type", kind)
        self.send_header("Content-Length", str(len(payload)))
        self.end_headers()
        self.wfile.write(payload)

    def do_GET(self):
        models = {"object": "list", "data": [{"id": "fake-model", "object": "model"}]}
        self.reply("application/json", json.dumps(models).encode())

    def do_POST(self):
        body = json.loads(self.rfile.read(int(self.headers.get("Content-Length", 0))) or b"{}")
        base = {"id": "chatcmpl-fake", "created": 0, "model": "fake-model"}
        if not body.get("stream"):
            message = {"role": "assistant", "content": "pong"}
            choice = {"index": 0, "message": message, "finish_reason": "stop"}
            out = dict(base, object="chat.completion", choices=[choice], usage=USAGE)
            self.reply("application/json", json.dumps(out).encode())
            return
        chunks = [
            {"choices": [{"index": 0, "delta": {"role": "assistant", "content": "pong"}, "finish_reason": None}]},
            {"choices": [{"index": 0, "delta": {}, "finish_reason": "stop"}], "usage": USAGE},
        ]
        events = [json.dumps(dict(base, object="chat.completion.chunk", **chunk)) for chunk in chunks]
        stream = "".join(f"data: {event}\n\n" for event in events + ["[DONE]"])
        self.reply("text/event-stream", stream.encode())


ThreadingHTTPServer(("127.0.0.1", 8765), Handler).serve_forever()
