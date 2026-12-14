# Phase 2b: The first Go endpoint

Open My Account and the SPA calls `/api/me` on the same origin. `openapi-fetch` checks the request against TypeScript generated from `api/openapi.yaml`; the same contract generates the Go route and response type. The account menu compares the returned ID with the Supabase session ID. This is diagnostic only: the SPA still reads and writes its catalog through Supabase.

## Follow one request

1. Traefik uses the more specific `/api` prefix and forwards to `Service/api`; `/app/` still reaches nginx. `backend/cmd/orderly` assembles the process. The generated `net/http` route registers `identity.Handler.GetMe` on a `ServeMux`. Think Spring controller mapping, but with an explicit registration call.
2. `GetMe` verifies the configured project’s JWT and trusts only the resulting subject UUID. The only SQL parameter comes from that subject. Like a JDBC parameter, `$1` binds a value rather than interpolating it into SQL. The role bypasses RLS, so the filter—not Postgres policy—is the ownership boundary. The integration test sends a competing query-string ID and still gets only the caller’s row.
3. The query inherits request cancellation and adds a three-second deadline. `pgxpool.Pool` is shared, like a Java connection pool. One pool caps simultaneous connections to the Supavisor session endpoint at four. A DB outage fails readiness and returns `503` from the endpoint; liveness stays green. SIGTERM drains active HTTP requests before the pool closes.
4. The API image contains only the Go binary and CA roots. CI builds and publishes both architectures, then writes the SHA pin; Flux reconciles Git without CI holding cluster credentials. The connection URL and legacy signing secret are runtime data, not image inputs. The role audit checks privileges gained from `PUBLIC` as well as direct grants.

## Exercises

- Run `go test -run TestIdentityAndHealth ./internal/platform` in `backend/`. Predict which assertion fails if the SQL loses its subject predicate. Restore the predicate before committing.
- Compare `/healthz` with `/readyz` during a local database outage. Why would restarting the API on every DB failure make recovery harder?
- Change the ID schema in `api/openapi.yaml` and regenerate both sides. Which types change, and why doesn’t code generation verify the signature or enforce ownership?
