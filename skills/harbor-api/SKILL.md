---
name: harbor-api
description: Work with Harbor's v2.0 REST API — call existing endpoints or extend them via api/v2.0/swagger.yaml, make gen_apis, and handlers under src/server. Use for Harbor API clients, swagger changes, or handler implementation.
---

# Harbor REST API v2.0

## Spec and docs

- OpenAPI 2.0 spec in-repo: [`api/v2.0/swagger.yaml`](../../api/v2.0/swagger.yaml)
- Base path: `/api/v2.0`
- Auth: HTTP basic (and empty security for some public routes such as `GET /health`)
- Interactive explorer: Swagger UI embedded in a running Harbor, or open the raw YAML in the [Swagger Editor](https://editor.swagger.io/?url=https://raw.githubusercontent.com/goharbor/harbor/main/api/v2.0/swagger.yaml)

User-facing API documentation is published on [goharbor.io/docs](https://goharbor.io/docs/).

## Call the API against a running Harbor

Examples (replace host, project, and credentials):

```sh
# No auth
curl -sS "https://<hostname>/api/v2.0/health"

# Basic auth — list projects
curl -sS -u "admin:<password>" \
  "https://<hostname>/api/v2.0/projects"

# Search projects/repositories
curl -sS -u "admin:<password>" \
  "https://<hostname>/api/v2.0/search?q=library"
```

Common operationIds from the swagger file include `getHealth`, `search`, `listProjects`, `createProject`, `listRepositories`, `listArtifacts`, `scanArtifact`, and configuration / LDAP helpers. Always confirm path, method, and parameters in `swagger.yaml` before inventing flags or query names.

OCI image push/pull uses the registry distribution API on the same host (Docker/OCI clients), not only `/api/v2.0`.

## Extend or change the API (in this repo)

From CONTRIBUTING.md (Harbor v2.0+):

1. Edit `api/v2.0/swagger.yaml` only as the source of truth.
2. Lint the spec: `make lint_apis` (Spectral via Make).
3. Regenerate server stubs: `make gen_apis`  
   This runs go-swagger against `api/v2.0/swagger.yaml` into `src/server/v2.0` (models + restapi). Those generated trees are gitignored — regenerate locally; do not hand-maintain them.
4. Implement or update handlers under `src/server/v2.0/handler` (and controllers/managers/dao as needed under `src/controller`, `src/pkg`, etc.).
5. Add unit tests; use testify mocks and `make gen_mocks` when interfaces change (`src/.mockery.yaml`).
6. Run `make go_check` before sending the PR.

`make compile_core` depends on `lint_apis` and `gen_apis`, so a normal core compile also regenerates APIs.

## Client generation

```sh
make swagger_client
```

Use this when you need a generated API client from the same swagger; prefer the swagger file over guessing request shapes.
