# Migration Plan: Supabase SPA → Go backend on a home mini PC

Status: **Phase 1 complete — production SPA on k3s; Phase 2b implemented locally, production rollout pending.**
Owner: the repository maintainer. Last updated: 2026-12-13.

This is the master plan. Every AI session working on the migration starts here; see [`workflow.md`](./workflow.md) for how to run those sessions. Decisions live in [`adr/`](./adr/README.md); this file holds the phases, their status, and open questions.

## Goals

- Move all data and business logic off Supabase onto a single home mini PC I operate.
- Learn Go backend development and single-node Kubernetes ops (k3s, Flux GitOps, Grafana Cloud).
- Shrink the frontend to UI plus typed API calls: ranking math, pair selection, filtering/sorting, tag syncing, and category seeding move to the server.
- Keep the app working at the end of every phase. No big-bang cutover.

## Non-goals (for now)

- Running multiple services from the start. Begin as a **modular monolith** ([ADR-0001](./adr/0001-modular-monolith.md)); splitting into services is optional and comes last.
- High availability or zero-downtime deploys. Downtime is acceptable; cheap matters more.
- A persistent staging environment ([ADR-0007](./adr/0007-no-persistent-staging.md)).
- Anonymous/guest users in the MVP. The data model is designed for them and they're implemented after the MVP ([ADR-0008](./adr/0008-anonymous-ready-identity.md)).
- Any post-MVP feature (see [Post-MVP backlog](#post-mvp-backlog-constraints-on-the-mvp)). The MVP only keeps the doors open that the backlog lists; it does not build these features.

## Target architecture

```mermaid
flowchart LR
  U[Browser] -->|HTTPS| CF[Cloudflare proxy<br/>DNS, TLS edge, cache]
  CF -->|requests over outbound tunnel| CD[cloudflared]
  subgraph HOME[Beelink mini PC · single-node k3s]
    CD -->|cluster HTTP| T[Traefik ingress<br/>k3s]
    T -->|/| LAND[landing page placeholder<br/>static]
    T -->|/app/| WEB[web: static SPA]
    T -->|/api| API[orderly-api: Go modular monolith<br/>identity · catalog · ranking]
    API --> PG[(Postgres StatefulSet)]
    MJ[goose migration Job] --> PG
    BK[pg_dump CronJob] --> PG
    FX[Flux<br/>source + kustomize controllers] -.reconciles.-> T
    AL[Grafana Alloy] -.metrics/logs.-> GC
  end
  BK -->|encrypted dumps| R2[(Cloudflare R2)]
  GC[Grafana Cloud free tier]
  API -->|password reset| RS[Resend]
  GH[GitHub repo + Actions + GHCR] -.Git pull.-> FX
```

- **Same origin.** The landing page is at `/`, the SPA at `/app/`, and the API at `/api/`, all on one domain ([ADR-0009](./adr/0009-url-layout-landing-app-api.md)), so no CORS. Sessions use cookies (`HttpOnly`, `Secure`, `SameSite=Lax`) plus an `Origin` header check for CSRF.
- **Single home node.** A Beelink with an Intel N100, 16 GB RAM, 512 GB storage, and one 2.5 GbE port runs the cluster. It remains a single point of failure; physical and home-network recovery are explicit work in Phases 1, 6, and 7.
- **Tunnel ingress.** Cloudflare Tunnel provides the public path without a static public IP or inbound router ports. `cloudflared` forwards to Traefik over cluster-internal HTTP, so the old Origin CA/cert-manager choice is removed. Full rationale in [ADR-0010](./adr/0010-home-mini-pc-cloudflare-tunnel.md).
- **The API contract is OpenAPI.** `api/openapi.yaml` is the source of truth:
  - Go server stubs are generated with `oapi-codegen`.
  - Frontend TypeScript types are generated with `openapi-typescript`. That tool emits types only (no runtime code), so it's paired with `openapi-fetch` to make the calls typed.
  - This replaces `src/types/database.types.ts` as the shared frontend/backend contract.

### Target repository layout

The SPA moves to `web/` in Phase 2a.

```text
api/openapi.yaml            # API contract
backend/                    # Go module
  cmd/orderly/              # main: HTTP server
  cmd/migrate/              # goose runner (k8s Job entrypoint)
  internal/identity/        # users, sessions, password reset, (later) guests
  internal/catalog/         # categories, items, tags, filtering/sorting
  internal/ranking/         # Glicko-1, comparisons, pair queue, calibration
  internal/platform/        # config, db pool, logging, metrics, http middleware
  migrations/               # goose SQL/Go migrations (from Phase 6)
web/                        # React SPA (moved from repo root)
deploy/
  base/                     # Kustomize base: api, web, postgres, jobs
  overlays/prod/            # prod patches; staging overlay can be copied from this later
  flux/                     # Flux GitRepository + Kustomization objects
  secrets/                  # SOPS-encrypted secrets only
infra/                      # Cloudflare/OpenTofu + documented bare-metal host provisioning
docs/                       # this plan, ADRs, workflow, learning notes
```

Module boundaries:

- `catalog` and `ranking` may depend on `identity` only through an interface they define. They never depend on each other directly.
- Cross-module reads go through Go interfaces, not shared tables.
- This keeps a later service split mechanical.

## Phases

Each phase is one branch and one PR (or one per sub-step if a phase is large), merged into `main`. Each phase ends with **exit criteria**: things I can observe working, not just "the code compiles".

| #   | Phase                                  | Status              |
| --- | -------------------------------------- | ------------------- |
| 0   | Planning docs, ADRs, workflow          | ✅ done             |
| 1   | Infrastructure foundation              | ✅ done             |
| 2   | Go skeleton + CI/CD + repo restructure | 🟡 in progress      |
| 3   | Catalog API + frontend port            | ⬜                  |
| 4   | Ranking in Go                          | ⬜                  |
| 5   | Own auth (sessions, Resend)            | ⬜                  |
| 6   | Data cutover to self-hosted Postgres   | ⬜                  |
| 7   | Hardening and observability            | ⬜                  |
| 8   | Anonymous guest users (post-MVP)       | ⬜                  |
| 9   | Optional: extract services             | ⬜                  |

**MVP = Phases 1–7.** That gives a fully self-hosted app with my own auth, no Supabase, and monitoring and backups.

### Phase 1: Infrastructure foundation

Bring up the mini PC and deploy pipeline while the app itself keeps using Supabase from the browser. Rework the saved `phase-1a-infra` draft rather than discarding it: preserve the portable baseline fixes, CI/Docker/nginx, Kubernetes base, and Flux work; replace the DigitalOcean ADR and provider-bound provisioning.

#### Phase 1a: Hardware and host foundation

- Use the Beelink Mini S12 Pro with wired Ethernet and a DHCP reservation. Verified BIOS power recovery is **Chipset → PCH-IO Configuration → State after G3 → S0 State**. The M.2 SATA disk identifies as `SSD 512GB` and passed SMART overall health with no logged errors.
- Run without a UPS initially; document the unclean-shutdown risk. Recovery targets are **RPO ≤24 hours** and **RTO ≤24 hours**. Nightly backups begin in Phase 6 and the full timed recovery drill remains in Phase 7.
- Install Ubuntu Server 24.04 LTS and provision through `infra/ansible/playbook.yml`. Configure the `ops` user, key-only SSH, unattended upgrades, LAN/Tailscale firewall rules, and Tailscale for private remote administration. Do not expose SSH or the Kubernetes API through the router or store a Tailscale auth key in Git.
- Install k3s with bundled Traefik and local-path storage. Keep production images on `linux/amd64`; retain `linux/arm64` while local k3d needs it.
- Use `docs/runbooks/mini-pc-setup.md` and `docs/runbooks/mini-pc-recovery.md` for hardware/BIOS setup, OS reinstall, private remote access, power loss, and offline recovery credentials. Include the age private key and Cloudflare/account recovery requirements after Phase 1b creates them.

#### Phase 1b: Cluster ingress and GitOps

- Use the registered `orderly.foo` domain. Test the tunnel at `smoke.orderly.foo`; leave the apex and Vercel unchanged until 1c.
- Look up the existing Cloudflare zone and manage the tunnel and proxied smoke DNS record in OpenTofu with encrypted R2 state ([ADR-0012](./adr/0012-encrypted-opentofu-state-in-r2.md)). Leave zone-wide TLS and redirect settings unchanged. Verify state recovery before relying on the stack; OpenTofu does not provision the host.
- Deploy `cloudflared` with its token stored through SOPS + age. Route the public hostname through the outbound tunnel to Traefik's cluster-internal HTTP Service. No Origin CA certificate or cert-manager is needed for this path.
- Flux bootstrap with only `source-controller` and `kustomize-controller` ([ADR-0005](./adr/0005-gitops-flux-sops.md)). Document the manual bootstrap and secret-recovery steps.
- Grafana Alloy ships node metrics and pod logs to Grafana Cloud, with metric filtering from day one to stay inside the free tier.

**Phase 1b kickoff and verification:**

- Confirm access to Cloudflare, GitHub/GHCR, and Grafana Cloud. When ready for cluster work, bring the Beelink online and confirm Tailscale SSH access and a `Ready` k3s node. Leave router ports unforwarded.
- Verify the `VITE_SUPABASE_URL` and `VITE_SUPABASE_ANON_KEY` GitHub Actions variables, a CI-built `linux/amd64` image that the cluster can pull, and a real image tag in the production overlay before reconciling the SPA.
- Verify Flux reconciles the intended Git revision, a public HTTPS smoke request reaches Traefik through the tunnel, and node metrics and pod logs appear in Grafana Cloud. An SPA smoke deploy can prove the path without disconnecting Vercel.
- Update the deploy and recovery guides with the manual Flux bootstrap, SOPS age key recovery, and OpenTofu state recovery. Keep the age private key and required account-recovery credentials available off-host.

#### Phase 1c: Application cutover

- Serve the current SPA from the cluster (nginx image built in CI and pushed to GHCR), then point the domain at the tunnel and disconnect Vercel.
- Compare Vercel's effective build settings with the CI/nginx image and smoke-test the cluster build before disconnecting Vercel.
- Add the new domain to Supabase Auth's Site URL and redirect URLs.
- Check that the off-host recovery material is accessible and that the saved age key can decrypt the committed Secrets. The fresh-OS and R2 restore drills are combined in Phase 7 per [ADR-0014](./adr/0014-combine-recovery-drills.md).

**Exit criteria:**

- `https://<domain>` serves the app through Cloudflare Tunnel, deployed by Flux from a Git commit.
- Router ports 80, 443, 22, and 6443 are not forwarded to the host; private administration works through the selected LAN/VPN path.
- Logs and node metrics are visible in Grafana Cloud.
- Vercel is disconnected.
- The recovery material is accessible off-host, the saved age key decrypts the committed Secrets, and the runbooks document the rebuild steps. This does not verify a fresh-OS rebuild.

### Phase 2: Go skeleton, CI/CD, repo restructure

Phase 2a moves the SPA and its PWA to `/app/`; Phase 2b adds and deploys the Go API. Production URL changes and existing-install verification are required for 2a; follow the [deploy guide](../deploy/README.md#phase-2a-move-the-spa-to-app).

- Move the SPA into `web/` and fix the build, Vite config, ESLint, and CI paths.
- Serve the SPA under `/app/` (Vite `base`, PWA scope and start URL, nginx routes, Supabase Auth Site URL and redirect URLs) with a placeholder at `/`, per [ADR-0009](./adr/0009-url-layout-landing-app-api.md). The existing Traefik catch-all stays in place until 2b. Check that an already-installed PWA picks up the new scope.
- Go module in `backend/`:
  - `net/http` server, `slog` JSON logs, Prometheus `/metrics`, `/healthz` and `/readyz` endpoints.
  - `pgx` connection pool and config from environment variables.
  - Graceful shutdown.
- `api/openapi.yaml` with a first endpoint (for example `GET /api/me`). Code generation for both sides, with CI failing if the generated code is out of date.
- Connect to Supabase Postgres through the **Supavisor session pooler**. It supports IPv4; the [direct database host](https://supabase.com/docs/guides/database/connecting-to-postgres#endpoints-and-ip-versions) is IPv6-only unless the project has the IPv4 add-on.
- The project uses legacy HS256. Verify Supabase access tokens server-side and use the verified `sub` UUID as the caller ID ([ADR-0015](./adr/0015-transitional-api-identity.md)). Remove the verifier and secret in Phase 5.
- **The API database role bypasses RLS.** Scope every owned read or write to the verified caller (`auth.users.id` for `GET /api/me`, `user_id` for catalog and ranking). Verify effective database grants and prove cross-user isolation independently of RLS.
- GitHub Actions: path-filtered jobs, `golangci-lint`, `go test` (using `testcontainers-go`), multi-arch image build pushed to GHCR, then a commit of the new image tag into `deploy/overlays/prod`.

**Exit criteria:**

- Merging to `main` deploys a new API image via Flux with no manual steps.
- `GET /api/me` returns my user ID when called from the SPA with my Supabase session.

### Phase 3: Catalog API + frontend port

- Endpoints for categories (including builder and reorder), items (CRUD, server-side sort and filter across all field types), and tags (CRUD, plus attach/detach on an item in a single request).
- **Keep sort/filter extensible** so post-MVP location and search features add to it rather than rewrite it:
  - Sorting and filtering are a list of typed clauses (field, operator, value), handled by one handler per field type. Adding a type or operator is a new handler, not a change to every endpoint.
  - Room for a computed sort key in the request shape. Distance and the distance-vs-quality blend need inputs (the user's coordinates, a weight) that aren't columns.
- **Typed location values.** The `location` field type already exists in the frontend (`LocationValue { address, coordinates: { lat, lng } | null }`; the builder offers it; filtering is `contains` on the address only). The Go `catalog` module validates that shape on write and stores it unchanged. Geocoding and distance stay out of scope.
- Server-side replacements:
  - the client-side filtering in `useCategoryItems`
  - the tag diffing in `useItemForm.handleTagSync`
  - the `ensureUserCategories` seeding and legacy migration logic
  - the `seed_user_categories` and `get_tags_for_category` RPCs
- Frontend hooks become `openapi-fetch` calls. `supabase.from(...)` is removed everywhere except comparisons and auth.
- Port feature by feature (items → tags → categories) as separate PRs if that's easier.

**Exit criteria:**

- Every catalog flow works through `/api` with no `supabase.from` left in catalog code.
- The ownership test covers every endpoint.

### Phase 4: Ranking in Go

- Glicko-1 (rating update plus RD time decay) as pure Go functions, with table-driven tests ([ADR-0003](./adr/0003-glicko-in-go.md)).
- `POST /api/comparisons`: one transaction that locks both items with `SELECT … FOR UPDATE`, updates rating, RD, `comparison_count` and `last_compared_at`, and inserts the audit row. Returns the updated ratings.
- **Parity test:** replay the stored `comparisons` history (before/after rating and RD are recorded for every match) through the Go code and compare against the SQL results within a tolerance.
- Move pair-queue generation and the 3-round calibration from `useComparisonQueue` to `GET /api/categories/{id}/comparison-queue` (and calibration endpoints). Replace the duplicated confidence bands (RD 150/250) with values returned by the API or one shared constant.
- Retire the `handle_comparison` RPC. This also fixes its missing ownership check.

**Exit criteria:**

- Comparisons and calibration work end to end through the API.
- The parity test passes.
- `useComparisonQueue` is reduced to UI state only.

### Phase 5: Own auth

Still running on the Supabase database, so the auth cutover happens separately from the data move.

- `users` and `sessions` tables in `public` (via a Supabase CLI migration; [ADR-0006](./adr/0006-goose-migrations.md) covers the tooling switch later).
  - Copy each existing user's `id`, email, and bcrypt hash from `auth.users`, **keeping the UUIDs**.
  - Repoint the four `user_id` foreign keys from `auth.users(id)` to `public.users(id)`.
  - Drop the RLS policies and any remaining `auth.uid()` functions. **Keep RLS enabled** on every table: with RLS on and no policies, Supabase's API roles are denied everything, while the Go API's role (which bypasses RLS) still works.
- **Security gate, required before merge.** Supabase stays live through Phase 5, and on existing projects every new `public` table is automatically granted to the `anon` and `authenticated` roles ([Supabase docs](https://supabase.com/docs/guides/database/data-api)). The anon key ships in the SPA bundle, so `users` and `sessions` (password hashes, session hashes) would be readable over Supabase REST. The Go ownership checks don't cover that route. In the same migration that creates these tables:
  - `REVOKE ALL` on `users`, `sessions`, and the reset-token table from `anon` and `authenticated`, plus `ENABLE ROW LEVEL SECURITY` with no policies.
  - Once the SPA no longer calls Supabase directly, either disable the Data API in the project settings or revoke those roles' access to the whole `public` schema.
  - **Verify:** `curl` Supabase REST (`/rest/v1/users`, `/rest/v1/sessions`) with the anon key, and again with a logged-in user's JWT. Both must return an error or an empty result. Record the output in the PR.
- Endpoints: register, log in, log out, `GET /api/me`, request password reset, reset password.
  - Opaque session token in a cookie; only its SHA-256 hash is stored in the database.
  - argon2id for new passwords; imported bcrypt hashes are verified and rehashed to argon2id on the next successful login.
  - Rate limiting on login and reset, keyed by `CF-Connecting-IP`. Before relying on it, verify propagation through `cloudflared`/Traefik and that direct origin access cannot bypass Cloudflare or spoof the header. In-memory implementation behind a small interface (one API replica makes this correct). A shared store is only needed with more than one replica.
- Resend: verify the domain (SPF/DKIM records added via OpenTofu), send reset emails as single-use tokens that expire in 1 hour and are stored hashed.
- Implement the anonymous-ready shape from [ADR-0008](./adr/0008-anonymous-ready-identity.md) (nullable email, `is_guest` flag, upgrade-in-place semantics) without exposing guest signup yet.
- Remove `@supabase/supabase-js` auth usage, `AuthContext`'s anonymous bootstrap, and the Supabase JWT verification path.

**Exit criteria:**

- I can log in with my existing password and see all my data.
- The password reset email arrives and works.
- No Supabase auth calls remain in `web/`.
- Supabase REST can't read `users` or `sessions` with either the anon key or a user JWT (security gate above).

### Phase 6: Data cutover

- Postgres StatefulSet (same major version as Supabase: **17**, per `supabase/config.toml`) on a local-path volume. Use an image that ships with or can add the `pg_trgm`, `postgis`, and `pgvector` extensions (for example a `postgis/postgis:17-*` base), so post-MVP features need no image or major-version change. Enable only what the MVP uses.
- A goose baseline migration generated from the then-current `public` schema, with Supabase-specific objects removed. The old `supabase/migrations/` folder is archived, not replayed. This also sidesteps the invalid `CREATE TYPE IF NOT EXISTS` in the initial migration.
- goose runs as a Kubernetes Job before each API rollout, with the advisory-lock session locker enabled.
- Backups: a `pg_dump` CronJob that encrypts with `age` and uploads to Cloudflare R2. Start nightly unless the Phase 1a recovery-point objective requires a shorter interval; old dumps are pruned by a retention policy. The single local disk is never the only copy.
- Rehearse locally first: restore a Supabase data-only dump into a local Postgres with the baseline schema, check row counts, and log in.
- Cutover:
  1. Put the app in maintenance mode.
  2. Take the final `pg_dump --data-only` of the `public` tables and restore it. Keep an encrypted copy off-host until Phase 7 verifies an R2 restore.
  3. Switch the API's database URL.
  4. Smoke test.
  5. Confirm the scheduled backup job produces a fresh encrypted dump in R2 that can be fetched and decrypted off-host. Pause Supabase only after the cutover checks pass. Delete the project only after at least 30 days and a successful Phase 7 restore from R2.
- Remove `supabase/` tooling, the `db:*` npm scripts, `database.types.ts`, and the `supabase` dev dependency.

**Exit criteria:**

- The app runs entirely on the home mini PC.
- The encrypted R2 backup can be fetched and decrypted off-host. The restore drill takes place in Phase 7.

### Phase 7: Hardening and observability (MVP complete)

- Grafana dashboards for request rate, errors, latency, DB pool, and Postgres basics. Alerts (to my phone) for API down, high error rate, a failed backup job, disk over 80%, missing node telemetry, and tunnel failure. Use an external probe/absence alert that still fires when the whole host or home connection is down.
- Add SMART/NVMe storage-health and temperature monitoring; test UPS graceful shutdown and automatic power restoration if a UPS is installed.
- Optional OpenTelemetry traces.
- Resource requests and limits on every pod; liveness and readiness probes.
- Dependency updates via Renovate or Dependabot. Image scanning in CI (for example Trivy).
- Rewrite `AGENTS.md` (and add `backend/AGENTS.md` and `web/AGENTS.md` if useful) to describe the new architecture. Update the README and host/recovery runbooks.
- Rehearse disaster recovery end to end: reinstall the mini PC or a replacement x86_64 host using the runbooks and off-host credentials, bootstrap Flux, restore an encrypted R2 backup into fresh Postgres, and verify the public app and login. Time the full drill. If erasing the only live disk, first freeze writes and independently restore and verify a fresh off-host backup per [ADR-0014](./adr/0014-combine-recovery-drills.md).

**Exit criteria:**

- The disaster-recovery drill passes.
- Alerts fire in a test.
- Docs describe the new system only.

### Phase 8: Anonymous guest users (post-MVP)

Per [ADR-0008](./adr/0008-anonymous-ready-identity.md):

- Guest session creation, with Cloudflare Turnstile and per-IP rate limiting.
- Seeded sample data for new guests.
- Upgrade-in-place: adding an email and password to the same user row means no data migration.
- A cleanup CronJob for inactive guests.
- A UI banner prompting guests to save their account.

### Phase 9 (optional): Extract services

Extract `ranking` (and possibly `identity`) into separately deployed services:

- service-to-service auth
- per-service database schemas and roles
- an explicit internal API between services

Only worth doing once the module boundaries have held up through Phases 3–8.

## Learning approach

I'm not hand-writing any part of this; AI writes all the code. To still learn from it, every phase's close-out produces `docs/learning/phase-N-<slug>.md`. It's a guided walkthrough of what was built, the Go idioms used, the trade-offs, and suggested exercises. I also review each PR closely and keep my own notes.

## Post-MVP backlog (constraints on the MVP)

These features are **not** planned or designed yet; each gets its own kickoff after Phase 7. This section records only what the MVP must do (or avoid) so they stay cheap to add later.

| Feature                                                                                             | What the MVP must do now                                                                                                                                                                                                                                                 | Deliberately left for later                                                                                                                                       |
| --------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `location` field: geocoding, distance sort/filter, distance-vs-quality slider, address autocomplete | Validate and store the existing `LocationValue` shape in Phase 3. Keep sort/filter extensible with room for a computed sort key (Phase 3). Use a Postgres image that can add PostGIS (Phase 6).                                                                          | Geocoding provider choice, distance computation (Haversine in Go vs PostGIS), blending formula, autocomplete UX, and a denormalized coordinates column or index   |
| Map view                                                                                            | Nothing beyond the location items above. Coordinates are already part of the stored value.                                                                                                                                                                               | Map library and tile source                                                                                                                                       |
| Global search (fuzzy first, semantic later)                                                         | `catalog` stays the only owner of item reads, so search becomes one more catalog query. Use a Postgres image that can add `pg_trgm` and `pgvector` (Phase 6). Rough RAM budget: keep about 500 MB free for a future embedding model (ADR-0010's 16 GB host leaves room). | Search API shape, ranking of results, Levenshtein vs trigram similarity, embedding model and storage, deep links into item details (needs a router under `/app/`) |
| Static landing page for SEO                                                                         | Reserve `/` and serve the SPA at `/app/` (ADR-0009, Phase 2). Keep the API and emailed links off `/`.                                                                                                                                                                    | Page content, second Vite entry vs plain static files, sitemap, Open Graph tags                                                                                   |
| Redis/Valkey                                                                                        | Nothing new to build. Phase 5 puts the rate limiter and session lookup behind small Go interfaces with in-memory/Postgres implementations, so a Redis or Valkey implementation can be swapped in later.                                                                  | Whether to add it (rate limiting, session cache, geocode cache, search-as-you-type cache), and Redis (AGPL) vs Valkey (BSD)                                       |

## Open questions

Resolve each at the kickoff of the phase named in brackets, and record the answer here or in an ADR.

- [Phase 3] Exact API shape for dynamic-field filtering and sorting (query parameters vs a POST search body).
- [Phase 4] Tolerance for the Glicko parity test. The SQL used `numeric` and decay depends on `last_compared_at`, so replay results may drift slightly.
- [Phase 6] Backup retention length and R2 lifecycle rules.
- [Phase 6] Which Postgres 17 image (official, PostGIS, or a custom one with `pgvector` added) satisfies the extension requirement above while keeping the restore from Supabase straightforward.

## Phase log

Append one line per completed phase: date, PR link, and one sentence on anything that deviated from this plan.

- 2026-10-23 — Phase 0: plan, ADRs 0001–0008, workflow, and phase skills written.
- 2026-10-24 — Phase 0 follow-up: post-MVP backlog constraints and ADR-0009 (URL layout) added.
- 2026-11-04 — Phase 1 re-plan: ADR-0010 replaces VPS hosting with the home Beelink and Cloudflare Tunnel; the partial Phase 1a implementation draft is saved on `phase-1a-infra`.
- 2026-11-04 — Phase 1a implementation (`phase-1a-infra`): DigitalOcean/cloud-init was replaced with Cloudflare-only OpenTofu and Ubuntu/Ansible host provisioning; Origin CA dependencies were removed and Mini S12 Pro runbooks added. OpenTofu, Ansible syntax, Kustomize, frontend, formatting, and safety-review checks pass.
- 2026-11-18 — Phase 1a complete: Ubuntu/Ansible provisioning is idempotent, Tailscale administration and k3s are ready, SSH/UFW and SMART checks pass, and clean-shutdown AC restoration automatically returned the host to service.
- 2026-12-01 — Phase 1a merged in [PR #15](https://github.com/michael-antar/orderly/pull/15). The frontend baseline is fixed on `main`: lint, all 32 tests, and the production build passed; no scope change.
- 2026-12-01 — Phase 1b Cloudflare slice (`phase-1b-cloudflare`): the smoke-only apply created three resources; DNS resolved, the live re-plan found no changes, and the encrypted snapshot recovered in a separate private R2 bucket with plan exit code `0`. The test credential and bucket were removed. The apex, zone-wide settings, and Vercel were untouched.
- 2026-12-02 — Phase 1b cluster slice (`phase-1b-cluster-ingress`): k3s pulled the CI image; Flux reconciled the review branch; the public health check and browser SPA smoke passed; the maintainer saw metrics and logs in Grafana Explore. Alloy reported successful Loki writes and no dropped entries.
- 2026-12-03 — Phase 1b complete: [PR #18](https://github.com/michael-antar/orderly/pull/18) merged, Flux self-management resumed, and both Kustomizations were Ready on `main@sha1:d1de005a1fab1417f35573e22ff45144552a74a6` with public smoke HTTPS working.
- 2026-12-03 — Phase 1c (`phase-1c-app-cutover`): staged the apex routing changes and moved the fresh-OS and R2 restore drills to Phase 7. The deployed Vercel and smoke SPAs use the same Supabase project and root PWA scope.
- 2026-12-03 — Phase 1c complete: Flux reconciled [PR #20](https://github.com/michael-antar/orderly/pull/20) from `main`; both Tunnel health checks returned `ok`, and Supabase login and password reset worked at `orderly.foo`. The maintainer confirmed no router port forwards, fresh Loki logs and node metrics, the saved encrypted state snapshot, and the paused Vercel deployment returning `503`. The off-host age key decrypted both Secrets. The recovery drills remain in Phase 7.
- 2026-12-12 — Phase 2a (`phase-2a-web-app-path`): moved the web build under `web/` and added the landing page, PWA migration, and auth callback forwarding without changing Traefik's catch-all.
  - Local checks: `npm ci`, `npm run lint`, `npm run test:run` (32 passed), `npm run build`, and `kubectl kustomize deploy/overlays/prod` passed. The built image served both host rules in k3d: landing and SPA loaded, `/api/me` returned `404`, and `/healthz` returned `ok`. Chromium retired the old root worker, activated the app worker, retained same-origin storage, and forwarded synthetic query and fragment callbacks. These checks did not verify an installed launcher, real reset emails, or production Flux.
- 2026-12-13 — Phase 2a accepted after [PR #22](https://github.com/michael-antar/orderly/pull/22). On the Beelink, Flux `prod` was Ready at `main@sha1:1f357717c2c3faa3614b37ef6b8d3e4adbe50ee6` and the ready web Deployment used image tag `e42aaee0bfa0924caf9cc2b19d2a0f3b8ac7a182`. Both public hosts served the landing page at `/`, the SPA and new manifest under `/app/`, `ok` at `/healthz`, and `404` at `/api/me`. The maintainer confirmed the Supabase URL settings, existing-account login, old and new password-reset links, and old and new PWA installs.
  - Next: kick off 2b to confirm signing mode and deliver `/api/me`, the ownership test, and the CI → Flux API rollout. Include a manual Postman smoke check with a test-account access token kept local, and a second request without a token. Phase 2 remains in progress.
- 2026-12-13 — Phase 2b (`phase-2b-go-api`): Go/TypeScript bindings, ownership and health tests, and k3d routes passed. The browser verified a fixture session through Traefik and kept the SPA usable when the API stopped. Branch [API CI](https://github.com/michael-antar/orderly/actions/runs/49230440860) and [Web CI](https://github.com/michael-antar/orderly/actions/runs/49230440810) published and pinned their images. The API SHA is publicly available for both architectures. Legacy HS256 mode is recorded in ADR-0015.
  - Next: finish the [pre-merge production gates](../deploy/README.md#phase-2b-deploy-the-api): audit the actual Supabase role, provision the encrypted Secret, and check the PR pin gate. After maintainer merge, observe CI and Flux without forced reconciliation and verify a real Supabase session in the browser and Postman. Both production exit criteria remain open.
