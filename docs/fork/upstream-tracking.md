# Upstream tracking

## What upstream publishes

- **`release/2.45`** in `portainer/portainer` is the public Community Edition code. It is upstream's default branch and still gets security and bug fixes. `develop` was archived as `archive/develop-2026-10`.
- **Portainer 3.x** has no public source. Only its release notes and documentation are public, in `portainer/portainer-docs` (`release-notes.md` on the newest `3.x` branch).

## Fixes from 2.45

1. Fetch `upstream` and list `main..upstream/release/2.45`.
2. Merge (do not rebase or squash) into `sync/upstream-<date>`, so the next merge stays simple.
3. Build, typecheck and run both test suites. Compare failures with `main`.
4. Review, then merge into `main`.

If upstream moves its default branch again, stop and decide on the new base by hand.

## Features from 3.x

1. Read the release notes for versions newer than the last one reviewed below.
2. Add anything useful for standalone Docker to the [feature shortlist](feature-shortlist.md).
3. Build our own version from the public description of the behaviour. Never copy code, assets or text from Business Edition images or bundles.

Security entries matter most: check that each one that applies to us has a matching fix in `release/2.45`. If it does not, treat it as a bug in our fork.

## Last reviewed

| Source                  | Reviewed up to                       | Date       |
| ----------------------- | ------------------------------------ | ---------- |
| `upstream/release/2.45` | `8c2f71647`                          | 2026-12-30 |
| 3.x release notes       | 3.2.1 (features only for 3.0 to 3.2) | 2026-12-30 |
