# api-gateway

API Gateway di Go stdlib: routing path-prefix ke upstream, auth API key, dan
rate limiting per client — semuanya dari satu file config YAML.

## Fitur

- **Routing**: request diteruskan ke upstream dengan path prefix terpanjang
  yang cocok (via `httputil.ReverseProxy`). Path tak dikenal → 404 JSON.
- **Auth API key**: route dengan `auth: true` mewajibkan header `X-API-Key`
  yang terdaftar di config; selain itu 401.
- **Rate limiting**: token bucket per client (key = API key, atau IP bila
  tanpa API key), ditulis sendiri tanpa library. Melebihi budget → 429.
- **Request ID**: setiap request diberi `X-Request-ID` (UUIDv4) bila belum
  ada, di-echo ke response, dan ikut dicatat di log.
- **Health check**: `GET /healthz` → `200 {"status":"ok"}` tanpa auth.

## Build & run

```sh
go build ./...
go run ./cmd/gateway -config config.yaml
```

## Struktur

```
cmd/gateway/          entry point: load config, start server
internal/config/      parsing + validasi config YAML
internal/proxy/       router prefix terpanjang + reverse proxy
internal/middleware/  requestID → logging → rate limit → auth
internal/ratelimit/   token bucket per client
internal/server/      perakitan handler (termasuk /healthz)
```

## Contoh config

```yaml
listen: ":8080"

routes:
  - prefix: "/api/users"
    upstream: "http://localhost:9001"
    auth: true
  - prefix: "/api/orders"
    upstream: "http://localhost:9002"
    auth: false

api_keys:
  - "demo-key-1"

rate_limit:
  rps: 10
  burst: 20
```

Catatan:

- `listen` default `:8080`; `rate_limit.burst` default `ceil(rps)`.
- Omit `rate_limit` (atau set `rps: 0`) untuk menonaktifkan rate limiting.
- Prefix dicocokkan per segmen: `/api` cocok dengan `/api/x` tapi tidak
  dengan `/apix`. Path diteruskan ke upstream apa adanya (tanpa strip prefix).
- `/healthz` tidak kena rate limit dan auth supaya probe load balancer
  selalu murah dan andal.

## Contoh pemakaian

```sh
# Health check (tanpa auth)
curl -i http://localhost:8080/healthz

# Route publik
curl -i http://localhost:8080/api/orders

# Route ber-auth: tanpa key → 401
curl -i http://localhost:8080/api/users/42

# Route ber-auth: dengan key → 200
curl -i -H "X-API-Key: demo-key-1" http://localhost:8080/api/users/42
```

## Pengembangan

```sh
go build ./...
go vet ./...
go test ./...
```
