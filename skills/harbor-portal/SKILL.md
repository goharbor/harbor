---
name: harbor-portal
description: Develop the Harbor web portal (Angular + Clarity) under src/portal — install deps, proxy to a Harbor core, run, lint, and test. Use for Harbor UI, portal, or Clarity/Angular work.
---

# Harbor portal (UI)

The portal lives in [`src/portal`](../../src/portal). It is an Angular app using the Clarity Design System. Shared UI pieces also live under `src/portal/lib` (`@harbor/ui`). Follow [`src/portal/README.md`](../../src/portal/README.md).

## Prerequisites

- Node version from `src/portal/.nvmrc` (use `nvm install` / `nvm use` in that directory).
- A reachable Harbor backend (local `make install` stack or another environment) for API calls through the dev proxy.

## One-time setup

```sh
cd src/portal
nvm install
nvm use
npm install
# If postinstall did not run:
npm run postinstall
cp proxy.config.mjs.temp proxy.config.mjs
```

Edit `proxy.config.mjs` so the dev server forwards to your Harbor core URL. The file is gitignored — do not commit local proxy secrets. Behind a corporate proxy, configure the agent in that file as noted in the portal README.

## Run

```sh
cd src/portal
npm run start
```

Open https://localhost:4200 (dev server uses TLS: `ng serve --ssl true`).

## Lint and test

```sh
cd src/portal
npm run lint
npm run test
```

Library package tests (from CONTRIBUTING.md):

```sh
cd src/portal/lib
npm run test
```

## Implementation notes for agents

- Prefer existing Clarity / Harbor UI patterns in `src/portal` and `src/portal/lib` over new component systems.
- Angular / Clarity version expectations are tabulated in CONTRIBUTING.md for older Harbor lines; for current `main`, trust `src/portal/package.json` and `.nvmrc`.
- User-facing documentation screenshots and install guides belong in [goharbor/website](https://github.com/goharbor/website), not only this repo's `docs/` tree.
- Backend API contracts come from `api/v2.0/swagger.yaml`; align UI calls with that spec (see the `harbor-api` skill).
