# Deploy guide

Production runs at [orderly.foo](https://orderly.foo/) through Cloudflare Tunnel. Flux reconciles the SPA, tunnel connector, and Grafana Alloy on the Beelink Mini S12 Pro. `smoke.orderly.foo` reaches the same SPA. The old Vercel project is disconnected from Git and paused, not deleted.

| Path                       | Contents                                                           |
| -------------------------- | ------------------------------------------------------------------ |
| `infra/`                   | Cloudflare-only OpenTofu and Ubuntu/Ansible host provisioning      |
| `deploy/base/`             | Namespace, Deployments, and ClusterIP Services for Web and API      |
| `deploy/overlays/prod/`    | Web and API image pins, Traefik ingress, cloudflared, and Alloy     |
| `deploy/flux/flux-system/` | Exported minimal Flux installation and Git reconciliation objects  |
| `deploy/secrets/`          | SOPS-encrypted tunnel and Grafana Cloud credentials |

Flux runs only `source-controller` and `kustomize-controller`. There is no `flux bootstrap`; the exported objects are applied once by hand, after which Git is the source of truth.

## Phase 1a: provision the host

Follow `docs/runbooks/mini-pc-setup.md`. The short command sequence after installing Ubuntu and copying the example inventory is:

```sh
ansible-playbook -K -i infra/ansible/inventory.ini infra/ansible/playbook.yml
ssh ops@<lan-address>
sudo k3s kubectl get nodes
```

The playbook installs and enables Tailscale but does not authenticate it. Run `sudo tailscale up` interactively on the host, then verify remote administration before depending on it. Do not store a Tailscale auth key in this repository.

The host firewall denies unsolicited inbound traffic by default. SSH and the Kubernetes API are allowed only from the configured LAN CIDR or through `tailscale0`. Router ports 80, 443, 22, and 6443 must remain unforwarded.

## Kubeconfig

After Tailscale is connected, copy the kubeconfig over SSH and use an SSH tunnel for administrative Kubernetes access:

```sh
ssh ops@<tailscale-address> sudo cat /etc/rancher/k3s/k3s.yaml > ~/.kube/orderly.yaml
ssh -N -L 6443:127.0.0.1:6443 ops@<tailscale-address> &
export KUBECONFIG=~/.kube/orderly.yaml
kubectl get nodes
```

The kubeconfig already points at `127.0.0.1:6443`. Stop the SSH tunnel when it is no longer needed.

## Cloudflare state and tunnel

Do this from the operator workstation, not the Beelink. Confirm `orderly.foo` is an active Cloudflare zone. Create a dedicated private R2 bucket outside OpenTofu and issue bucket-scoped Object Read & Write credentials. Keep a separate Cloudflare API token scoped to Cloudflare Tunnel Edit for the account and Zone Read and DNS Edit for `orderly.foo`. Store both credentials and a generated high-entropy state passphrase in the password manager.

Copy `infra/terraform.tfvars.example` to `infra/terraform.tfvars` and enter the Cloudflare account ID. Load `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY`, `CLOUDFLARE_API_TOKEN`, and `TF_VAR_state_passphrase` into the environment from the password manager without printing them or entering their values in shell history. Set `R2_BUCKET` to the bucket name and export `AWS_ENDPOINT_URL_S3` as its S3 endpoint (`https://<account-id>.r2.cloudflarestorage.com`, or the jurisdiction-specific endpoint).

```sh
tofu -chdir=infra init -backend-config="bucket=$R2_BUCKET"
plan_dir=$(mktemp -d)
tofu -chdir=infra plan -out="$plan_dir/cloudflare.tfplan"
```

If a local or other remote state already exists, stop and inventory it before migrating; never start a second state for the same resources. On the live Phase 1b state, the cutover plan should add the apex CNAME and update the tunnel routes in place. The smoke record and the tunnel itself should not be replaced or destroyed. Zone-wide TLS and redirect settings are not managed by this stack. Retrieve the connector token separately for SOPS during cluster setup.

Apply only the reviewed saved plan with `tofu -chdir=infra apply "$plan_dir/cloudflare.tfplan"`, with one operator and no concurrent writers. After applying, download the raw encrypted `cloudflare.tfstate` object from R2 (not `tofu state pull`) into secure storage outside R2. Follow the [state recovery runbook](../docs/runbooks/mini-pc-recovery.md#recover-cloudflare-opentofu-state).

## Flux bootstrap

Before reconciling, confirm that the overlay pins a pullable CI-built image, the encrypted Secrets are present, and `kubectl` points to the intended k3s cluster. Restore the original age private key from the password manager into a permissions-restricted file outside the repo. Don't generate a replacement key for recovery: it won't decrypt the committed ciphertext.

```sh
kubectl apply --server-side -f deploy/flux/flux-system/gotk-components.yaml
kubectl wait --for=condition=Established --timeout=60s \
  crd/gitrepositories.source.toolkit.fluxcd.io \
  crd/kustomizations.kustomize.toolkit.fluxcd.io
kubectl -n flux-system create secret generic sops-age \
  --from-file="age.agekey=$HOME/orderly-sops.agekey"
kubectl apply --server-side -f deploy/flux/flux-system/gotk-sync.yaml
flux get sources git
flux get kustomizations
kubectl -n orderly get pods
```

The Secret creation step is for a fresh cluster. If `sops-age` already exists, verify it holds the matching key before continuing; don't overwrite it as part of a normal rollout.

### Testing a branch before merging

`GitRepository/orderly` points at `main`. To reconcile a branch instead:

```sh
flux suspend kustomization flux-system
kubectl -n flux-system patch gitrepository orderly --type merge \
  -p '{"spec":{"ref":{"branch":"<branch>"}}}'
```

After merging, run `flux resume kustomization flux-system`, then reconcile `flux-system`, source `git orderly`, and Kustomization `prod`, in that order. Verify the source and applied revision are on `main`; don't leave Flux pinned to a review branch.

## Smoke checks

- `curl -fsS https://smoke.orderly.foo/healthz` returns `ok`; after the Phase 2a rollout, `/` shows the landing page and `/app/` renders the SPA. This path does not require Origin CA or cert-manager.
- In Grafana Explore, query Prometheus for `node_memory_MemAvailable_bytes{cluster="orderly",instance="orderly-1"}` and Loki for `{cluster="orderly",namespace="orderly"}`. Request `/app/` and find the corresponding nginx access log by timestamp; `/healthz` deliberately does not log, and query strings and referrers are omitted to protect auth callbacks.
- Alloy sends a node-metric allowlist at a 60-second scrape interval and reads pod logs in `orderly`, `flux-system`, and `kube-system` through the Kubernetes API. The Grafana access-policy token needs only `metrics:write` and `logs:write` on the target stack.

## Phase 1c: publish the apex and retire Vercel

1. Compare the effective Vercel production root, Node version, install/build commands, output directory, environment, headers, and rewrites with `.github/workflows/web.yml`, `Dockerfile`, and `nginx/default.conf`. Confirm the smoke build uses the same Supabase project without copying key values into the PR. Open the smoke site in a clean browser profile and check anonymous startup and an email-linked account's data.
2. Verify the [off-host recovery material](../docs/runbooks/mini-pc-recovery.md#offline-recovery-material). Verify that the router does not forward 80, 443, 22, or 6443 and that SSH over Tailscale still works. Do not reinstall Ubuntu for this cutover.
3. After the PR merges, run `flux get sources git -n flux-system` and `flux get kustomizations -n flux-system`. Confirm `prod` applied the merged `main` revision. Run `kubectl -n orderly get ingress web` and verify it includes both `orderly.foo` and `smoke.orderly.foo`.
4. Review the live Cloudflare DNS and the saved OpenTofu plan before applying it. If an unexpected apex record exists, stop rather than overwriting it. Apply and snapshot state as above. `curl -fsS https://orderly.foo/healthz` and `curl -fsS https://smoke.orderly.foo/healthz` must both return `ok`.
5. In Supabase Auth URL Configuration, save the old settings for rollback. Set the Site URL to `https://orderly.foo` and allowlist the exact `https://orderly.foo/` redirect. In a clean browser profile, sign in with an email-linked account, reload and check existing data, and follow a test recovery link to the apex. Sessions on the Vercel origin do not follow the hostname change. No Supabase rows should be deleted.
6. Request `https://orderly.foo/index.html?check=phase-1c-<unique-value>` and find the matching nginx access log and fresh node metrics using the Grafana checks above.
7. Disconnect the Vercel project's Git integration and [pause the project](https://vercel.com/docs/projects/managing-projects#pause-a-project-from-the-dashboard) without deleting it. Check that `https://orderly-rank.vercel.app/` returns `503 DEPLOYMENT_PAUSED` and that the apex still serves the app. Update the GitHub repository website to the apex.

**Cutover rollback:** Keep or resume Vercel at its old URL and restore the previous Supabase Auth URL settings. If withdrawing the apex, review an inverse OpenTofu plan against the same live state; remove only the apex record and route and preserve the smoke path. Do not roll back live infrastructure by overwriting its state.

## Phase 2a: Move the SPA to `/app/`

1. Before merge, record the current web image tag and Supabase Auth URL settings. In Auth → URL Configuration, add `https://orderly.foo/app/` and `https://smoke.orderly.foo/app/` to Redirect URLs without removing the existing root redirects. Keep Site URL unchanged until the new image is live. Request a test reset email from the old app; do not open it yet.
2. After maintainer merge, `flux get kustomizations -n flux-system` must show `prod` Ready at the web tag-bump revision. On both hosts, check `/healthz` returns `ok`, `/` serves the landing page, and `/app/` opens the app. Check `/api/me` returns `404`, not SPA HTML.
3. Set the Supabase Auth Site URL to `https://orderly.foo/app/`. Sign in with an existing test account and confirm its data is unchanged. Follow the old reset email and a newly requested one through to a password change on the test account. Do not copy callback URLs to logs or PRs.
4. Launch a PWA installed before the rollout. Confirm it moves to `/app/`, retains the session, and replaces the root registration with one scoped to `/app/`. Close the app and launch it again from the original installation without reinstalling.

**Rollback:** restore the previous Auth Site URL and pin the prior web image tag through a PR. Leave the root and app redirect URLs allowlisted during rollback. A browser that already migrated may need to reopen `/` to register the restored worker; do not clear its site data or session.

## Phase 2b: Deploy the API

### Before merging

1. Provision `orderly_api` on Supabase as a dedicated `LOGIN BYPASSRLS` role with no role memberships, no ownership, `USAGE` on `auth`, and `SELECT (id)` on `auth.users`. Set its password through a secure operator workflow (for example `\password orderly_api` in an administrator `psql` session). Do not use the project owner credential in the API. If the managed database cannot provide these grants, stop the rollout.
2. Run `psql -X -v ON_ERROR_STOP=1 -f deploy/api-role-audit.sql` as the administrator, using a securely configured connection. The only application data privilege must be the ID read. Both comparison RPC flags being true is a blocker: PostgreSQL grants `EXECUTE` to `PUBLIC` by default, and revoking only from `orderly_api` does nothing to that grant. To narrow reachability, review the effective ACLs and preserve required caller access with explicit grants before removing any `PUBLIC` grant. Re-run the audit and smoke-test a comparison and category seeding with a test account after any grant change. Do not make blanket revocations on the hosted project.
3. Take the Supavisor **Session pooler** endpoint from the dashboard on port `5432`. Use `orderly_api.<project-ref>` as the username, a URI-encoded password, and `sslmode=verify-full&sslrootcert=system`. Verify a connection over TLS as this role. Keep the runtime `DATABASE_URL`, `SUPABASE_URL` (HTTPS project origin), and `SUPABASE_JWT_SECRET` (legacy signing secret, not an API key) in a permissions-restricted env file outside the repo. Encrypt before writing tracked files:
   ```sh
   set -o pipefail
   encrypted=$(mktemp)
   kubectl -n orderly create secret generic orderly-api \
     --from-env-file="$secure_api_env" --dry-run=client -o yaml \
     | sops --encrypt --input-type yaml --output-type yaml \
         --filename-override deploy/secrets/orderly-api.yaml /dev/stdin > "$encrypted" \
     && mv "$encrypted" deploy/secrets/orderly-api.yaml
   ```
   Add `orderly-api.yaml` to `deploy/secrets/kustomization.yaml`. Verify the saved age key can decrypt the new Secret without displaying its contents, and remove the plaintext env file when no longer needed. Only the encrypted YAML goes into Git.
4. The phase-branch CI build seeds the first SHA pin via its bot commit. Make the GHCR `orderly-api` package public for the anonymous cluster pull, and confirm the PR's `verify-api-pin` job passes on the pinned head. If the bot push occurred after the PR opened and did not trigger PR checks, push an empty commit to refresh them. Do not merge without the real image pin and audited, encrypted Secret.

### After merging

- Observe `main` CI publish `orderly-api:<sha>` and write the tag-bump commit. Without forcing reconciliation, run `flux get kustomizations -n flux-system` and `kubectl -n orderly rollout status deployment/api`; `prod` must be Ready at the tag-bump revision with the matching image. Check memory headroom on the node.
- On both hosts, `/`, `/app/`, and nginx `/healthz` still respond. `curl -sS -o /dev/null -w '%{http_code}\n' https://orderly.foo/api/me` returns `401` without a token. `/readyz` and `/metrics` are internal to the API Service.
- Sign in to `/app/` with an existing test account and open **My Account**. Expect **API identity verified** and a `200` in Network from `/api/me` with the account's UUID. In Postman, use a test-account access token in a local, unsynced request: expect `200` with the same UUID, then `401` after removing the bearer header. Do not copy the token into logs, screenshots, or PR evidence.
- If rollout fails, restore the previous API pin through a PR. On the first rollout, withdraw the two `/api` ingress paths instead so `/api/me` falls back to nginx's `404`. Neither rollback changes the SPA's Supabase session or data.

## Rolls and rollback

- **New SPA build:** CI pushes `ghcr.io/michael-antar/orderly-web:<sha>` and commits the tag bump to `deploy/overlays/prod/kustomization.yaml`. Flux applies it within five minutes.
- **Rollback:** `git revert` the tag-bump commit and let Flux reconcile, or pin `newTag` to the previous SHA. Images are content-addressed by commit SHA and never overwritten.
- **Host rebuild:** follow the [recovery runbook](../docs/runbooks/mini-pc-recovery.md), then repeat the Flux setup above. The fresh-OS and database restore drills are combined in Phase 7.
