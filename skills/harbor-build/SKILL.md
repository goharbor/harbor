---
name: harbor-build
description: Build, configure, install, start, and tear down Harbor from this source tree with Make and harbor.yml. Use when compiling Harbor, running make install/start/down, or preparing a local registry for development.
---

# Build and run Harbor from source

Official end-user installs use release binaries or the Helm chart from [goharbor.io docs](https://goharbor.io/docs/). Use this skill for a **development** build from the Harbor git checkout. Details: [compile guide](https://goharbor.io/docs/edge/build-customize-contribute/compile-guide/) and [CONTRIBUTING.md](../../CONTRIBUTING.md).

## Prerequisites

From the compile guide / README:

- Docker (README: 20.10.10-ce+ for installs; compile guide lists 17.05+)
- docker-compose 1.18.0+ (or Compose V2)
- make, git
- Go as required by the Harbor version table in CONTRIBUTING.md (optional if building with the official Golang image via `COMPILETAG=compile_golangimage`)

## Configure

```sh
cp make/harbor.yml.tmpl make/harbor.yml
```

Edit `make/harbor.yml` before install:

- Set `hostname` to a real hostname or host IP — **not** `localhost` or `127.0.0.1` (Harbor must be reachable by external clients / containers).
- Change `harbor_admin_password` and database password before any non-throwaway use.
- Configure `http` / `https` (certificate paths) as needed.

`make/harbor.yml` is gitignored; do not commit secrets.

## Build and install

From the repository root:

```sh
# Preferred when you do not rely on a local GOPATH toolchain:
make install COMPILETAG=compile_golangimage

# Or, with a matching local Go toolchain:
make install
```

`make install` runs compile → build images → prepare → start. On success the Make output ends with guidance that you can visit Harbor.

Other lifecycle targets from the Makefile:

```sh
make compile          # core, jobservice, registryctl binaries
make build            # component images
make prepare          # render configs from harbor.yml
make start            # start the compose stack
make down             # stop the stack
make restart          # down, prepare, start
make gen_tls          # generate internal TLS material via the prepare image
make cleanall         # binaries, images, generated compose/config/packages
```

Optional Trivy scanner during prepare/install is controlled by Make flags documented in the compile guide (`TRIVYFLAG`, and `./prepare --with-trivy` in `make/install.sh`).

## Release packaging (maintainers)

```sh
make package_online
make package_offline
```

Verify published release tarball signatures with Cosign as documented in README.md and `docs/signature-verification.md` (from v2.15.0).

## Kubernetes

For Kubernetes, use the separate [harbor-helm](https://github.com/goharbor/harbor-helm) chart — not this Make-based docker-compose path.

## After install

- Open the portal at the configured hostname.
- Default admin password is whatever you set in `harbor.yml` (`Harbor12345` in the template) — change it after first login.
- Component logs are under `/var/log/harbor/` on typical installs (see CONTRIBUTING.md issue-reporting notes).
