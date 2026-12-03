# Phase 1b: Cluster ingress and GitOps

## Cloudflare foundation

`infra/tunnel.tf` defines the proxied smoke hostname and the remotely managed tunnel route. Once the cluster connector is running, a request goes from Cloudflare's edge over its existing outbound tunnel connection to Traefik's internal HTTP Service, then to nginx. The apex and Vercel stay untouched. No Go code is involved.

`infra/versions.tf` keeps state in a private R2 bucket and encrypts state and saved plans before writing them. The bucket is created separately so initializing the backend does not depend on resources in the state it stores. A passphrase held outside the host decrypts state; bucket credentials alone do not. A raw encrypted snapshot outside R2 covers loss of the live object. The connector token uses a different recovery path: SOPS with age, not OpenTofu state.

## Verification boundary and exercises

The maintainer applied three resources with no changes or destroys, resolved `smoke.orderly.foo`, and ran a live plan that reported `No changes`. To rehearse recovery, the maintainer uploaded the raw encrypted state snapshot to a separate private R2 bucket, used read-only test credentials and the original passphrase from a fresh OpenTofu directory, and got `No changes` with exit code `0`. The test credential and bucket were then removed. No live state was overwritten.

The connector, Flux smoke deployment, and Alloy telemetry are a separate slice. Resolving DNS proves the Cloudflare edge record exists, not that requests reach Traefik.

- Trace `smoke.orderly.foo` from the proxied record to the Traefik Service. What is expected before a connector joins?
- Explain what a fresh checkout needs beyond Git to read state, and why restoring a snapshot into a separate bucket avoids risking the live copy.
