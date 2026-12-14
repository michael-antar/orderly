# 0015. Transitional API identity and database privileges

- Status: Accepted
- Date: 2026-12-13
- Phase: 2 (transition), 3, 4, 5 (replacement)
- Implements: [ADR-0002](./0002-auth-sessions-resend.md)

## Context

The current Supabase project uses legacy HS256 for user sessions. The SPA still uses Supabase for session lifecycle and data; the first Go endpoint adds an independent trust boundary without moving sign-in or application data.

## Decision

Use the confirmed HS256 verifier through the transition, without rotating keys in Phase 2b. Verify the signature, project issuer, expiry, audience, and authenticated role. Accept both existing guest and permanent sessions because both are Supabase authenticated users. Only the verified UUID subject can select an identity row. Remove this verifier and its runtime secret in Phase 5.

Use one TLS-verified Supavisor session pool, with a dedicated login that bypasses RLS but has no role memberships and only the standing application data privilege needed in Phase 2b: `SELECT (id)` on `auth.users`. Audit effective privileges before deploying credentials, including grants inherited from `PUBLIC` and access to `SECURITY DEFINER` routines. No production owner/admin credential goes into the service. Grant future catalog and ranking privileges explicitly, and test ownership independently of RLS.

## Consequences

The legacy signing secret can mint credentials, so it is backend-only and never passed to build jobs or browsers. The authenticated endpoint depends on database reachability; API readiness reflects that dependency while liveness does not. A failed check does not change the browser's Supabase session or block its catalog flows.
