# 0012. Keep encrypted Cloudflare OpenTofu state in R2

- Status: Accepted
- Date: 2026-12-01
- Phase: 1b

## Context

Tunnel and DNS state must survive loss of the Beelink or the operator workstation. Local state with manual backups makes the most recent state depend on remembering to copy it after each apply.

## Decision

Use a dedicated private Cloudflare R2 bucket, created outside this OpenTofu stack, with bucket-scoped credentials. OpenTofu encrypts state and saved plans with AES-GCM using a password-manager-held passphrase. Keep an encrypted state snapshot outside R2 after each apply. The tunnel connector token is fetched separately for SOPS and is not an OpenTofu input or output.

One operator runs state-changing commands at a time; do not run applies from CI or concurrently. Keep recovery credentials and the encryption passphrase off-host and outside Git. Rehearse recovery from a clean checkout before relying on the setup.

## Consequences

Cluster loss does not remove state. Loss of Cloudflare access prevents normal backend access, and loss of the passphrase prevents decryption even with a snapshot. Bucket bootstrap and credential recovery are manual and documented in the mini-PC recovery runbook. The Phase 6 database backup bucket and credentials remain separate.
