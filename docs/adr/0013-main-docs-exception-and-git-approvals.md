# 0013. PR review with a non-operational docs exception

- Status: Accepted
- Date: 2026-12-03
- Phase: All phases
- Supersedes: [0011](./0011-main-push-policy-and-flux-pull.md)

## Context

Flux reconciles `main`. [ADR-0011](./0011-main-push-policy-and-flux-pull.md) removed GitHub's PR requirement so CI could push image-tag updates, while retaining PRs by policy. Reviewing code and operational changes before merge is useful; separately approving commit and PR text does not protect `main`.

## Decision

- Keep PRs for code and operational changes, including changes to repository and agent policy. An explicitly approved direct push may contain only non-operational documentation, such as README prose or learning notes. Check every outgoing commit against fresh `origin/main`; mixed or unclear scope requires a PR. Keep protection against force-push and deletion.
- Agents may commit and push their session branch without separate approval. Require explicit user authorization to open a PR or push directly to `main`, not to choose commit messages or PR titles and bodies. The user alone reviews and merges PRs. See [`AGENTS.md`](../../AGENTS.md#git--pull-requests) for the exact rules.
- Keep ADR-0011's deployment mechanics: CI's `GITHUB_TOKEN` pushes image-tag bumps without a PR. Those pushes do not retrigger workflows, and `deploy/**` remains outside the web push paths. Flux uses the manually applied `source-controller` and `kustomize-controller` configuration, pulls the public repo's `main` over HTTPS without credentials, and does not use `flux bootstrap`.

## Consequences

Small prose edits can skip PR overhead without bypassing review for deployment or behavior changes. The exception and approval gates are policy, not GitHub enforcement. Branch pushes publish changes to the public repository and can run CI, so they must remain scoped and free of secrets.
