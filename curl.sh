#!/bin/bash
# Send requests to all 8 endpoints of the rejection-testapp.
# Usage:
#   ./curl.sh                    # uses localhost:8080 (port-forward)
#   ./curl.sh http://myhost:9090 # uses custom base URL

BASE_URL="${1:-http://localhost:8000}"

echo "Sending requests to $BASE_URL ..."
echo

endpoints=(
  "/api/user"
  "/api/status"
  "/api/product"
  "/api/report"
  "/api/counter"
  "/api/config"
  "/api/header-change"
  "/api/enrich"
)

for ep in "${endpoints[@]}"; do
  echo "--- GET $ep ---"
  curl -s "$BASE_URL$ep"
  echo
  echo
done

echo "Done. All 8 endpoints hit."
