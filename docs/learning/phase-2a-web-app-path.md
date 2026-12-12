# Phase 2a: Move the SPA to `/app/`

The Vite project moved into `web/`. GitHub Actions installs and checks dependencies there; the Docker image copies the build into nginx's `app/` directory. The existing Traefik rules for both hosts still send traffic to the same Service. nginx serves the static placeholder at `/`, the SPA at `/app/`, and a `404` under `/api/` until Phase 2b. No Go or database changes in this slice.

## Installation identity is not worker scope

The old manifest had no `id`, so its start URL `/` was also its identity. The new manifest keeps that identity while moving its start URL and scope to `/app/`. The old manifest URL still resolves for browsers that check for updates there. The migration worker at `/sw.js` deletes only the legacy Workbox precache, unregisters itself, and sends open root windows into the app. A launcher can still remember `/` after the worker is gone, so the landing page forwards standalone launches too.

A path change does not change the origin. Browser storage and existing Supabase sessions carry over without moving credentials. Previously sent auth links can still return to `/`; the landing page forwards callback parameters to the SPA. New reset requests target `/app/`. The nginx access log omits query strings and referrers to avoid recording credentials from callbacks.

## Exercises

- Compare `/manifest.webmanifest` and `/app/manifest.webmanifest`. What changes if you remove the explicit `id` from the new manifest?
- Launch the original installation twice after rollout. Why does the second launch test a different path than the first?
- Trace a reset request from the browser to Supabase and back. Which URL must be allowed before the image rolls out, and why does rollback restore the Site URL rather than clear browser storage?
