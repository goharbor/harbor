---
name: harbor-contribute
description: Contribute code to Harbor with the project's DCO, branch, Make, test, and PR conventions. Use when opening Harbor PRs, signing commits, running make go_check, or following CONTRIBUTING.md.
---

# Contribute to Harbor

Follow [CONTRIBUTING.md](../../CONTRIBUTING.md). Prefer small, incremental PRs that leave `main` buildable after each merge.

## Before coding

1. Search existing [issues](https://github.com/goharbor/harbor/issues) and [PRs](https://github.com/goharbor/harbor/pulls). Large features need a proposal in [goharbor/community](https://github.com/goharbor/community/tree/main/proposals/new) first.
2. Branch from an up-to-date `main` (rebase; do not merge upstream into the feature branch):
   ```sh
   git fetch upstream
   git checkout main
   git rebase upstream/main
   git checkout -b <issue-number>-short-description
   ```
3. Match Go / Node versions to the tables in CONTRIBUTING.md and `src/portal/.nvmrc` for the Harbor version you target.

## Development model

Backend layout under `src/`: `controller` / manager / `dao`, with HTTP handlers under `src/server/`. Portal UI lives in `src/portal`. Generated API code is produced from `api/v2.0/swagger.yaml` — do not hand-edit generated `src/server/v2.0/{models,restapi}` trees.

Style: Golang community review comments; keep lines within about 120 characters for code and markdown.

## Validate locally

From the repository root:

```sh
make go_check      # gen_apis, mocks check, misspell, commentfmt, golangci-lint
```

Useful focused targets (see Makefile / CONTRIBUTING.md):

```sh
make compile_core
make compile_jobservice
make compile_registryctl
make gen_apis        # after editing api/v2.0/swagger.yaml
make gen_mocks       # after updating src/.mockery.yaml interfaces
```

Unit tests:

```sh
# Go package under test
cd src/<package> && go test -v ./...

# Portal library
cd src/portal/lib && npm run test
```

Prefer [testify/mock](https://github.com/stretchr/testify) for controller and manager tests; generate mocks with `make gen_mocks`.

## Commits and DCO

Harbor requires the Developer Certificate of Origin. Sign every commit:

```sh
git commit -s -m 'Subject in imperative mood'
```

Commit subjects: capitalize, imperative, no trailing period, keep the subject short; blank line then body that explains why. Reference issues with `Fixes #123` / `Closes #123` when applicable. Do not leave merge commits on the feature branch; rebase onto `upstream/main`.

## Pull requests

Use `.github/pull_request_template.md`: clear summary, linked issue, DCO accepted, tests green, docs impact considered (user-facing docs live in [goharbor/website](https://github.com/goharbor/website)). Apply a release-note label such as `release-note/docs` or `release-note/new-feature` as appropriate.

Security issues: never file publicly — use GitHub private vulnerability reporting (see SECURITY.md).

## Where to ask

- Slack: CNCF `#harbor-dev`
- Lists: harbor-dev@lists.cncf.io
- Bi-weekly community meetings (see community MEETING_SCHEDULE.md)
