# Rejection Testapp

A Go HTTP application designed to trigger unreplayable test case scenarios during Keploy autoreplay, for verifying the unreplayable reason display on the enterprise-ui recordings page.

It also exercises the recordings-chart **two-bucket split** (🔴 *Likely app behavior change* vs 🟡 *Keploy couldn't reproduce*) by producing at least one test case in each bucket — see [Bucket mapping](#bucket-mapping-red-vs-yellow).

## How It Works

The app exposes 8 API endpoints (plus `GET /healthz`) that behave differently based on the `APP_VERSION` environment variable:

- **`v1`** (default) — normal behavior used during **recording**
- **`v2`** — altered behavior used during **replay** that triggers unreplayable tests

## Endpoints

| Endpoint | Scenario | What Changes (v1 → v2) |
|---|---|---|
| `GET /api/user` | Response structure differs | `email` field removed from response |
| `GET /api/status` | Status code differs | `200 OK` → `500 Internal Server Error` |
| `GET /api/product` | Type change | `price`: `"29.99"` (string) → `29.99` (number) |
| `GET /api/header-change` | Content-Type differs | `application/json` → `text/plain` |
| `GET /api/report` | Non-JSON body | HTML body changes (currently passes — keploy auto-suppresses HTML diffs) |
| `GET /api/counter` | Root-level change | Root JSON string `"hello-v1"` → `"hello-v2"` |
| `GET /api/config` | Matched + unmatched outgoing calls | v1 calls 5 APIs (GET), v2 calls 2 same (GET) + 3 different (POST) |
| `GET /api/enrich` | Matched outgoing call + app-side diff | identical upstream `GET /users?id=1` (matches mock); v2 drops `email` from the app's own response |
| `GET /healthz` | — | Health check, always returns `200 ok` |

## Bucket mapping (red vs yellow)

The recordings chart splits failed (unreplayable) test cases into two buckets based on the backend's `classifyHighRiskFailure` verdict. The verdict depends on what happened to the app's **outgoing calls** during replay, not just the response diff:

| Endpoint | Outgoing calls at replay | Backend verdict (`assessmentReasons[0]`) | Chart bucket |
|---|---|---|---|
| `GET /api/enrich` | 1 matched, 0 unmatched | `keploy found matching mocks, please check your api behavior…` | 🔴 **Likely app behavior change** |
| `GET /api/config` | 2 matched, 3 unmatched | `unrecognized outgoing call` | 🟡 Keploy couldn't reproduce |
| `GET /api/user` | none | `api behavior flaky` (no matched call to prove faithful replay) | 🟡 Keploy couldn't reproduce |
| `GET /api/status` | none | `api behavior flaky` | 🟡 Keploy couldn't reproduce |
| `GET /api/product` | none | `api behavior flaky` | 🟡 Keploy couldn't reproduce |
| `GET /api/header-change` | none | `api behavior flaky` | 🟡 Keploy couldn't reproduce |
| `GET /api/counter` | none | `LOW_RISK_NO_NOISE` (not a high-risk verdict) | 🟡 Keploy couldn't reproduce |

**Why only `/api/enrich` is red:** the red bucket requires *positive evidence* that the inputs were reproduced faithfully — i.e. at least one outgoing call matched a mock and none went unmatched — yet the app's own response still diverged. `/api/enrich` keeps its upstream `GET /users?id=1` identical across v1/v2 (so the mock matches) and changes only its own output. Every other endpoint either makes no outgoing call (can't prove faithful replay → flaky → yellow) or has an unmatched call (`/api/config` → yellow).

### `/api/config` — Outgoing calls detail

This endpoint makes 5 HTTP calls to a separate `dep-service` deployment:

| Call | v1 (recording) | v2 (replay) | Result |
|------|----------------|-------------|--------|
| post | `GET /posts?id=1` | `GET /posts?id=1` | ✓ Matched |
| user | `GET /users?id=1` | `GET /users?id=1` | ✓ Matched |
| comments | `GET /comments?id=1` | `POST /comments` | ✗ Unmatched (method differs) |
| todo | `GET /todos?id=1` | `POST /todos` | ✗ Unmatched (method differs) |
| album | `GET /albums?id=1` | `POST /albums` | ✗ Unmatched (method differs) |

### Dependency service

The `dep-service` is a separate deployment that acts as an external dependency. It serves simple JSON responses on `/posts`, `/users`, `/comments`, `/todos`, `/albums`.

```bash
# Build and deploy dep-service
cd dep-service
docker build -t dep-service:latest .
kind load docker-image dep-service:latest --name kind
kubectl apply -f ../k8s/dep-service.yaml -n default
```

## Quick Start

### Build and deploy

```bash
# Build both images
docker build -t rejection-testapp:latest .
cd dep-service && docker build -t dep-service:latest . && cd ..

# Load into kind cluster
kind load docker-image rejection-testapp:latest dep-service:latest --name kind

# Deploy both
kubectl apply -f k8s/dep-service.yaml -n default
kubectl apply -f k8s/deployment.yaml -n default
```

### Verify both are running

```bash
kubectl get pods -n default -l app=rejection-testapp
kubectl get pods -n default -l app=dep-service
kubectl logs -n default -l app=rejection-testapp
```

## Sending Requests

### Option 1: Port-forward + curl.sh (recommended)

```bash
# Terminal 1: port-forward
kubectl port-forward -n default svc/rejection-testapp 8080:8080

# Terminal 2: send all requests
./curl.sh
```

### Option 2: Port-forward + manual curl

```bash
kubectl port-forward -n default svc/rejection-testapp 8080:8080

curl http://localhost:8080/api/user
curl http://localhost:8080/api/status
curl http://localhost:8080/api/product
curl http://localhost:8080/api/report
curl http://localhost:8080/api/counter
curl http://localhost:8080/api/config
curl http://localhost:8080/api/header-change
curl http://localhost:8080/api/enrich
```

### Option 3: From inside the cluster

```bash
kubectl run curl-test --rm -i --restart=Never --image=curlimages/curl -n default -- sh -c '
curl -s http://rejection-testapp:8080/api/user && echo
curl -s http://rejection-testapp:8080/api/status && echo
curl -s http://rejection-testapp:8080/api/product && echo
curl -s http://rejection-testapp:8080/api/report && echo
curl -s http://rejection-testapp:8080/api/counter && echo
curl -s http://rejection-testapp:8080/api/config && echo
curl -s http://rejection-testapp:8080/api/header-change && echo
curl -s http://rejection-testapp:8080/api/enrich && echo
'
```

### Option 4: Custom base URL

```bash
./curl.sh http://myhost:9090
```

## Testing Unreplayable Flows

### 1. Record (v1)

Start a recording session targeting `default` / `rejection-testapp` in the UI. In the **Auto replay** config (step 3), add environment variable `APP_VERSION = v2`. Then send requests using any method above.

### 2. Wait for autoreplay

Autoreplay will create a standalone pod with `APP_VERSION=v2`, replaying all recorded test cases against the altered behavior.

### 3. Verify on Recordings Page

Click **"Show Unreplayable"** on the recordings page. You should see unreplayable test cases with:

| Test Case | What you'll see |
|---|---|
| `/api/user` | Response structure differs — field `email` missing in replay |
| `/api/status` | Status code differs — `200` → `500` |
| `/api/product` | Response structure differs — `price` type changed |
| `/api/header-change` | Headers differ — Content-Type changed |
| `/api/report` | Currently passes — keploy auto-suppresses HTML body differences |
| `/api/counter` | Dynamic response — root-level value change |
| `/api/config` | Outgoing calls: 2 matched + 3 unmatched with View Mock / View Closest buttons |
| `/api/enrich` | 🔴 **Likely app behavior change** — upstream `GET /users?id=1` matched its mock, but the app dropped `email` from its own response |

### Expected UI for `/api/config`

```
⚠ Why is this test unreplayable?  ⓘ                        [Get Help]

  ┌──────────────────────┐  ┌──────────────────────────┐
  │ headers differ       │  │ response structure       │
  │                      │  │ differs                  │
  └──────────────────────┘  └──────────────────────────┘

  ▸ Response structure differs (12)

  ▸ Outgoing calls during replay (5)

  ✓ GET /posts?id=1                              [View Mock]
  ✓ GET /users?id=1                              [View Mock]
  ✗ POST /comments                              [View Closest]
  ✗ POST /todos                                 [View Closest]
  ✗ POST /albums                                [View Closest]
```

## Verifying via API

You can query the api-server directly to see the stored failure details for each test case:

```bash
TOKEN="<your-jwt-token>"
API="http://<api-server-host>:8083"

# List all test cases with failure details
curl -s "$API/k8s-proxy/testcases/metadata?namespace=default&deployment=rejection-testapp&clusterName=<cluster-name>&latestOnly=true" \
  -H "Authorization: Bearer $TOKEN" | python3 -m json.tool
```

Each unreplayable test case will have a `failureDetails` object with:

```json
{
  "reason": "HIGH_RISK_FAILURE",
  "risk": "HIGH",
  "categories": ["HEADER_CHANGED", "SCHEMA_BROKEN"],
  "statusCodeMatch": true,
  "expectedStatusCode": 200,
  "actualStatusCode": 500,
  "headerDiffs": [
    { "key": "Content-Length", "expectedValues": ["64"], "actualValues": ["39"] }
  ],
  "bodyType": "JSON",
  "bodyMismatch": true,
  "addedFields": ["error"],
  "removedFields": ["uptime"],
  "typeChanges": ["price"],
  "matchedCalls": [
    { "mockName": "mock-2", "protocol": "Http", "summary": "GET /posts?id=1" }
  ],
  "unmatchedCalls": [
    { "protocol": "HTTP", "actualSummary": "POST /comments", "closestMock": "mock-4" }
  ],
  "noiseExtractionFailed": true,
  "noiseFailureReason": "ROOT_LEVEL_CHANGE",
  "reasons": ["Removed fields: email"]
}
```

Not all fields are present on every test case — only the relevant ones for that specific failure.

## Known Behaviors

- `/api/report` (HTML body) currently **passes** autoreplay — keploy auto-suppresses non-JSON body differences
- `/api/config` outgoing calls use a separate `dep-service` deployment. The app uses `DisableKeepAlives: true` on the HTTP client so each call opens a new TCP connection for keploy to intercept
- The mock flow panel at the top may show fewer mocks than the "Outgoing calls" section — the mock flow uses the test-mock mapping (limited), while outgoing calls uses runtime data (complete)

## Local Development

```bash
# Run with v1 (recording behavior)
APP_VERSION=v1 go run main.go

# Run with v2 (replay behavior)
APP_VERSION=v2 go run main.go

# Send all requests
./curl.sh
```
