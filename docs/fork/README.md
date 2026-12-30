# About this fork

This is a modified version of [Portainer Community Edition](https://github.com/portainer/portainer), focused on standalone Docker. It is not made, endorsed or supported by Portainer.io.

Upstream's `LICENSE` (zlib) must stay in place, and altered versions must be plainly marked as such. The licence does not cover Portainer's name or logo, so choose our own before publishing releases or images.

- [Upstream tracking](upstream-tracking.md): how we take fixes from upstream and follow 3.x
- [Feature shortlist](feature-shortlist.md): what we could build for standalone Docker

## Branches and remotes

| Name                   | Purpose                                                    |
| ---------------------- | ---------------------------------------------------------- |
| `main`                 | Our product. Based on upstream `release/2.45`              |
| `sync/upstream-<date>` | A tested merge of upstream fixes, waiting for review       |
| `feat/...`, `fix/...`  | Our own work, using the commit format in `CONTRIBUTING.md` |
| `upstream` (remote)    | `https://github.com/portainer/portainer.git`, only fetched |

## Building and testing

Needs the Go version in `go.mod`, plus the Node and pnpm versions in `package.json`.

```sh
pnpm install
go build ./...
pnpm typecheck
go test ./...
pnpm exec vitest run --bail=0
```

If `/tmp` is small or has a quota, point Go somewhere else, or builds can fail without a clear error: `go env -w GOTMPDIR=$HOME/.cache/go-tmp`.

## Test baseline

Results for the unmodified code we forked from (`8c2f71647`, 2.45.6), on 2026-12-30. Compare against these before blaming a change.

| Check                                   | Result                                        |
| --------------------------------------- | --------------------------------------------- |
| `go build ./...`, `pnpm typecheck`      | Clean                                         |
| `go test ./...`                         | 4,271 passed, 65 skipped, 0 failed            |
| `vitest run`                            | 2,368 passed, 5 skipped, 12 todo, 1 timed out |
| Compose integration tests (real Docker) | Passed                                        |

- The timeout was in `edge-stacks/CreateView/tests/custom-templates.test.tsx`, which sits right at the 5-second limit. It passes when run alone. Run the UI tests on their own, because a busy CPU causes more of these.
- Skipped Go tests need a Kubernetes cluster, or GitHub and Azure credentials. To run the Compose ones, set `INTEGRATION_TEST=1` and run `Test_UpAndDown` in `api/exec` and `TestComposeProjectStatus` in `pkg/libstack/compose`. They create and remove their own containers.
- `pnpm install` rewrites `pnpm-lock.yaml` slightly (a checksum, and `@types/*` moved between sections). Upstream's published lockfile is exported from a private monorepo, so this is expected. Do not commit it with unrelated changes.
