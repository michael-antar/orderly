# Phase 1b: Cluster ingress and GitOps

## Cloudflare foundation

`infra/tunnel.tf` defines the proxied smoke hostname and the remotely managed tunnel route. Once the cluster connector is running, a request goes from Cloudflare's edge over its existing outbound tunnel connection to Traefik's internal HTTP Service, then to nginx. The apex and Vercel stay untouched. No Go code is involved.

`infra/versions.tf` keeps state in a private R2 bucket and encrypts state and saved plans before writing them. The bucket is created separately so initializing the backend does not depend on resources in the state it stores. A passphrase held outside the host decrypts state; bucket credentials alone do not. A raw encrypted snapshot outside R2 covers loss of the live object. The connector token uses a different recovery path: SOPS with age, not OpenTofu state.

## Verification boundary and exercises

The maintainer applied three resources with no changes or destroys, resolved `smoke.orderly.foo`, and ran a live plan that reported `No changes`. To rehearse recovery, the maintainer uploaded the raw encrypted state snapshot to a separate private R2 bucket, used read-only test credentials and the original passphrase from a fresh OpenTofu directory, and got `No changes` with exit code `0`. The test credential and bucket were then removed. No live state was overwritten.

## Live cluster verification

Flux's source controller fetched `phase-1b-cluster-ingress`; its Kustomize controller used the `sops-age` identity to decrypt Secrets and applied the overlay. k3s pulled the CI-built SPA image, and both the web and cloudflared Deployments rolled out. The public `/healthz` returned `ok`, and the browser rendered the Books view. The cluster should follow `main` after the review branch merges.

Alloy scrapes a short node-metric allowlist every minute and streams pod logs through the Kubernetes API; it doesn't mount container log files. Namespace-scoped bindings authorize pod discovery and log reads. The maintainer found Prometheus samples and Loki logs in Grafana Explore, and Alloy's Loki write counters showed accepted entries with zero drops. The earlier nginx marker wasn't found in Explore; the observed logs and delivery counters are the evidence for Loki. DNS alone would not have proved ingress or telemetry worked.

- Trace `smoke.orderly.foo` from the proxied record to the Traefik Service. What is expected before a connector joins?
- Explain what a fresh checkout needs beyond Git to read state, and why restoring a snapshot into a separate bucket avoids risking the live copy.
