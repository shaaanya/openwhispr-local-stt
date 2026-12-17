"""OpenAI-compatible /v1/audio/transcriptions over local Cohere Transcribe 2 Nano (transcribe.cpp).

Run: STT_MODEL=/path/model.gguf uv run --with transcribe-cpp python server.py
Client: base URL http://127.0.0.1:8080/v1, model "cohere-transcribe", any key.
English only. Model stays loaded; one request at a time.
"""
import array
import json
import os
import random
import subprocess
from email import message_from_bytes
from email.policy import HTTP
import threading
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

import transcribe_cpp

MODEL = os.path.expanduser(os.environ.get("STT_MODEL", "~/.local/share/openwhispr-local-stt/model.gguf"))
PORT = int(os.environ.get("STT_PORT", "8080"))
LOCK = threading.Lock()  # ponytail: one session, serialise; pool sessions if concurrency matters
model = transcribe_cpp.Model(MODEL)
session = model.session()


def decode(raw: bytes) -> array.array:
    """Any container ffmpeg reads -> 16 kHz mono float samples (exact zeros dithered, see pith stt_worker)."""
    out = subprocess.run(
        ["ffmpeg", "-v", "error", "-i", "pipe:0", "-f", "s16le", "-ac", "1", "-ar", "16000", "pipe:1"],
        input=raw, capture_output=True, check=True,
    ).stdout
    pcm = array.array("h", out)
    rng = random.Random(0)
    return array.array("f", ((x or rng.choice((-1, 0, 1))) / 32768 for x in pcm))


def transcribe(pcm: array.array) -> str:
    if len(pcm) < 1600:  # <0.1 s: runtime rejects it
        return ""
    with LOCK:
        try:
            return session.run(pcm, language="en").text.strip()
        except transcribe_cpp.OutputTruncated as e:  # repetition stop
            if e.partial_result is None:
                raise
            return e.partial_result.text.strip()


class H(BaseHTTPRequestHandler):
    def _send(self, code, body):
        data = json.dumps(body).encode()
        self.send_response(code)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def do_GET(self):
        self._send(200, {"data": [{"id": "cohere-transcribe", "object": "model"}]})

    def do_POST(self):
        if not self.path.rstrip("/").endswith("/audio/transcriptions"):
            return self._send(404, {"error": {"message": "not found"}})
        raw = self.rfile.read(int(self.headers["Content-Length"]))
        msg = message_from_bytes(b"Content-Type: " + self.headers["Content-Type"].encode() + b"\r\n\r\n" + raw, policy=HTTP)
        audio = next((p.get_payload(decode=True) for p in msg.iter_parts() if p.get_param("name", header="content-disposition") == "file"), b"")
        try:
            text = transcribe(decode(audio))
        except Exception as e:  # return the reason to the client instead of a dropped socket
            return self._send(500, {"error": {"message": f"{type(e).__name__}: {e}"}})
        self._send(200, {"text": text})


if __name__ == "__main__":
    print(f"listening on http://127.0.0.1:{PORT}/v1", flush=True)
    ThreadingHTTPServer(("127.0.0.1", PORT), H).serve_forever()
