"""
Run the Telegram bot + a tiny HTTP server on port 7860 for Hugging Face Spaces.
Spaces expect something on 7860; the bot uses polling and doesn't serve HTTP.
"""
import threading
from http.server import HTTPServer, BaseHTTPRequestHandler

# Port Hugging Face Spaces expects
PORT = 7860


class HealthHandler(BaseHTTPRequestHandler):
    def do_GET(self):
        self.send_response(200)
        self.send_header("Content-type", "text/plain")
        self.end_headers()
        self.wfile.write(b"Bot is running.")

    def log_message(self, format, *args):
        pass


def run_bot():
    from bot import main
    main()


def run_server():
    server = HTTPServer(("0.0.0.0", PORT), HealthHandler)
    server.serve_forever()


if __name__ == "__main__":
    # Server on 7860 so Hugging Face sees the Space as running
    server_thread = threading.Thread(target=run_server, daemon=True)
    server_thread.start()
    # Bot in main thread so a crash restarts the Space
    run_bot()
