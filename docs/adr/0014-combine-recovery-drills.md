# 0014. Combine the fresh-OS and R2 restore drills in Phase 7

- Status: Accepted
- Date: 2026-12-03
- Phase: 1c, 6, 7
- Amends: [0010](./0010-home-mini-pc-cloudflare-tunnel.md) (recovery-verification schedule only)

## Context

The Beelink has one SSD and no spare. The original schedule called for a fresh-OS drill during the SPA cutover, a separate R2 restore drill after the database cutover, and a timed end-to-end rebuild in Phase 7. A bare-metal drill now would erase the working host just to rehearse a subset of the Phase 7 procedure.

## Decision

- Phase 1c verifies that the off-host recovery material is accessible and that the saved age key decrypts the committed Secrets. Do not wipe or rebuild the host for this phase. Keep the successful Phase 1b encrypted OpenTofu state recovery as separate evidence.
- Phase 6 still rehearses the migration from Supabase locally, verifies the actual cutover, and checks that the scheduled backup can put a fresh encrypted dump in R2 that can be fetched and decrypted off-host. That does not prove the dump restores. Defer the standalone R2-to-Postgres recovery drill to Phase 7, not the pre-cutover rehearsal or nightly backups. Keep an encrypted copy of the final Supabase dump off-host until the Phase 7 R2 restore passes. Delete the paused Supabase project only after that restore succeeds and at least 30 days have passed.
- Phase 7 must prove both fresh-OS recovery and database restore in one timed drill. Prefer retaining the original disk. If the live disk is the only option, freeze writes and restore the fresh off-host backup into a separate Postgres instance; verify row counts and login before erasing anything. Keep writes frozen until the rebuilt host and restored database pass smoke checks.

## Consequences

Phase 1c can retire Vercel without erasing a working host. Phase 6 will have off-host copies whose restore is not yet proven; schedule Phase 7 before treating the RPO and RTO as demonstrated. A readable backup, healthy cluster, or successful migration from Supabase does not count as the recovery drill.
