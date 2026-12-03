# Deploy guide

Orderly's smoke deployment runs on single-node k3s on the Beelink Mini S12 Pro. Flux reconciles the SPA, Cloudflare Tunnel connector, and Grafana Alloy from Git. Vercel still serves production until Phase 1c.

| Path                       | Contents                                                           |
| -------------------------- | ------------------------------------------------------------------ |
| `infra/`                   | Cloudflare-only OpenTofu and Ubuntu/Ansible host provisioning      |
| `deploy/base/`             | Namespace, Deployment, and ClusterIP Service for the SPA           |
| `deploy/overlays/prod/`    | SPA image pin, Traefik ingress, cloudflared, and Alloy |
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
tofu -chdir=infra plan -out="$plan_dir/smoke.tfplan"
```

If a local or other remote state already exists, stop and inventory it before migrating; never start a second state for the same resources. For the first apply, expect three adds: the tunnel, its route configuration, and the smoke CNAME. Stop if the plan includes any other action. Zone-wide TLS and redirect settings are not managed by this stack. Apply only the reviewed saved plan with `tofu -chdir=infra apply "$plan_dir/smoke.tfplan"`, with one operator and no concurrent writers. After apply, download the raw encrypted `cloudflare.tfstate` object from R2 (not `tofu state pull`) into secure storage outside R2. Follow the [recovery rehearsal](../docs/runbooks/mini-pc-recovery.md#recover-cloudflare-opentofu-state).

Only `smoke.orderly.foo` points to the tunnel in Phase 1b; the apex and Vercel cutover are out of scope. Retrieve the connector token separately for SOPS during cluster setup.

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

- `curl -fsS https://smoke.orderly.foo/healthz` returns `ok`; opening `/` in a browser renders the SPA. This path does not require Origin CA or cert-manager.
- In Grafana Explore, query Prometheus for `node_memory_MemAvailable_bytes{cluster="orderly",instance="orderly-1"}` and Loki for `{cluster="orderly",namespace="orderly"}`. Check recent samples and pod logs, not just Alloy readiness. To generate an nginx log, request `/index.html` with a unique query parameter; `/healthz` deliberately does not log.
- Alloy sends a node-metric allowlist at a 60-second scrape interval and reads pod logs in `orderly`, `flux-system`, and `kube-system` through the Kubernetes API. The Grafana access-policy token needs only `metrics:write` and `logs:write` on the target stack.

## Rolls and rollback

- **New SPA build:** CI pushes `ghcr.io/michael-antar/orderly-web:<sha>` and commits the tag bump to `deploy/overlays/prod/kustomization.yaml`. Flux applies it within five minutes.
- **Rollback:** `git revert` the tag-bump commit and let Flux reconcile, or pin `newTag` to the previous SHA. Images are content-addressed by commit SHA and never overwritten.
- **Host rebuild:** follow `docs/runbooks/mini-pc-recovery.md`, then repeat the Phase 1b Flux bootstrap. Database restoration is added in Phase 6.
