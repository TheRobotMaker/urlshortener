# URL Shortener (backend)

This backend provides two HTTP endpoints:

- POST /shorten  -- body: {"url":"https://example.com"} -> returns short id and short_url
- GET  /r/{id}   -- redirects to the original URL

Environment variables:

- MONGO_URI (default: mongodb://localhost:27017)
- MONGO_DB (default: urlshortener)
- MONGO_COLLECTION (default: urls)
- SNOWFLAKE_NODE (default: 1)
- ADDR (default: :8080)
- PUBLIC_HOST (optional, used when building short_url responses)

Build:

cd backend
go build

Run (example):

MONGO_URI="mongodb://localhost:27017" go run ./

Example usage:

1) Shorten a URL
curl -X POST -H "Content-Type: application/json" -d '{"url":"https://example.com/path"}' http://localhost:8080/shorten

Response:
{
  "id": "118122219... (snowflake int)",
  "short": "f4Gz",
  "short_url": "http://localhost:8080/r/f4Gz"
}

2) Redirect
Open the short_url in a browser, or:
curl -v http://localhost:8080/r/f4Gz

Notes & suggestions:
- The short ID is produced by encoding the Snowflake int64 into base62; collisions are extremely unlikely because the DB key is the base62 value of the unique snowflake ID.
- You may want to add TTLs, analytics, or a MongoDB index on created_at depending on retention needs.
- For production, run behind TLS (set PUBLIC_HOST to the public host name or rely on r.Host when TLS is terminated at the server), and secure MongoDB access.
