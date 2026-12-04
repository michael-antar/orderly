# Phase 1c: Application cutover

## One app, two ingress hostnames

`infra/tunnel.tf` adds a proxied apex record and routes the apex over the existing tunnel. `deploy/overlays/prod/ingress.yaml` adds the matching Traefik host rule. Both names reach the same `web` Service and nginx image; the smoke hostname remains useful without another environment. Bringing up the Traefik rule from `main` before publishing DNS avoids pointing users at a host the cluster does not yet route.

Nothing moves in Supabase. The browser hostname changes, so its locally stored session does not follow it. An email-linked account can log in against the same Supabase project and reach the same data. The Supabase Auth Site URL also changes so newly sent links use the new origin.

## Compare the running sites, not just the build files

Before the cutover, both public origins returned HTML and a root-scoped Orderly manifest, and their JavaScript pointed to the same Supabase project. Their asset hashes differed, but the Vercel JS and CSS matched a local build byte-for-byte. The maintainer found no custom Vercel build settings beyond using Vite with `vite build`; the CI image uses `npm run build`, which additionally runs `tsc -b` before Vite.

The real cutover test was logging in and following a password-reset link at `orderly.foo`. An apex request also produced `phase-1c-apex-1796365692` in Grafana Loki with HTTP `200`, and Grafana Prometheus showed fresh `node_memory_MemAvailable_bytes` samples around 15 GB. After the maintainer disconnected Git and paused the Vercel project, the old origin returned `503` while the apex still loaded after a hard reload.

## Recovery boundary

There is no spare SSD. [ADR-0014](../adr/0014-combine-recovery-drills.md) puts the destructive fresh-OS drill and R2 database restore together in Phase 7. Phase 1c checks access to the off-host recovery material and age key; a router and a healthy connector cannot replace a missing key. Phase 6 still rehearses the actual Supabase data migration before cutover.

- Trace the apex request from public DNS to the nginx Service. Which layer would return a 404 if the Tunnel route exists but the Kubernetes host rule does not?
- Why can an email-linked user see the same data after logging in again while an old anonymous browser session cannot follow the new origin?
