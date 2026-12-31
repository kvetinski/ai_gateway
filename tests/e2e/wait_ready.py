"""Wait for migrations and the HTTP listener after Compose starts the gateway."""
import os
import sys
import time
import urllib.request


url = os.getenv("GATEWAY_URL", "http://127.0.0.1:8080").rstrip("/") + "/readyz"
deadline = time.monotonic() + 60
while time.monotonic() < deadline:
    try:
        with urllib.request.urlopen(url, timeout=2) as response:
            if response.status == 200:
                print("Gateway ready")
                break
    except OSError:
        pass
    time.sleep(1)
else:
    sys.exit("Gateway readiness timed out. Check docker compose logs gateway db ai.")
