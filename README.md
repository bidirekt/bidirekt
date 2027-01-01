<div align="center">

# 🤝 Bidirekt

**Catch breaking changes before production.**

Contract testing for microservices, without the test environment.

[Website](https://bidirekt.com) · [Docs](https://bidirekt.com/docs/) · [Try the demo](#try-it) · [Pricing](https://bidirekt.com/pricing/)

[![CI](https://img.shields.io/github/actions/workflow/status/bidirekt/bidirekt/ci.yml?branch=main&label=CI)](https://github.com/bidirekt/bidirekt/actions/workflows/ci.yml) [![Coverage](https://img.shields.io/endpoint?url=https://raw.githubusercontent.com/bidirekt/bidirekt/badges/coverage.json)](https://github.com/bidirekt/bidirekt/actions/workflows/ci.yml) [![Release](https://img.shields.io/github/v/release/bidirekt/bidirekt)](https://github.com/bidirekt/bidirekt/releases) [![License](https://img.shields.io/badge/license-BSL_1.1-blue)](LICENSE) [![Go](https://img.shields.io/github/go-mod/go-version/bidirekt/bidirekt)](go.mod)

</div>

Each service declares what it provides and what it reads. Before every deploy, `can-i-deploy` tells you whether the change breaks another service, which field, and how to fix it on each side. Nothing has to run: no test environment, no services to spin up, one step in CI. Works with REST and GraphQL.

This repository is the **broker**, the server that stores every contract and answers `can-i-deploy`. The [CLI](https://github.com/bidirekt/cli) talks to it from your machine and your pipeline.

## Try it

The petstore demo runs a breaking change, `can-i-deploy` catching it, and the fix. It needs Docker:

```sh
curl -sL bidirekt.com/demo | sh
```

## How it works

**1. Declare.** Each service keeps a contract in `contracts/`: what it provides and what it reads. This is `petstore_web`, which reads a pet from `petstore_api`:

```yaml
contract: bidirekt
consumes:
  petstore_api:
    rest:
      /pets/*:
        get:
          responses:
            200: Pet

schemas:
  Pet:
    type: object
    properties:
      name:
        type: string
      status:
        type: string
```

Write it by hand, or generate it from your code with the [TypeScript](https://github.com/bidirekt/typescript-sdk), [PHP](https://github.com/bidirekt/php-sdk) or [Go](https://github.com/bidirekt/go-sdk) SDK.

**2. Publish** each version to the broker: `bidirekt publish --participant petstore_web --version <commit>`.

**3. Ask before you deploy.** `petstore_api` drops `status` from `Pet` in version 2.0.0, while `petstore_web` still reads it in production:

```console
$ bidirekt can-i-deploy petstore_api --version 2.0.0 --environment production
petstore_api 2.0.0 cannot be deployed to production

petstore_web (1.0.0, deployed):
  Pet.status — petstore_api doesn't provide it, but petstore_web reads it
    → petstore_api: provide it
    → petstore_web: stop reading it, or handle its absence in the code and mark it optional there
      · GET /pets/* response 200 at "$.status" (petstore_web: Pet.status)
```

It exits `1`, so the pipeline stops before the deploy. After a deploy, `bidirekt record-deployment` tells the broker which version runs where.

## What it catches

| Break | What `can-i-deploy` says |
|---|---|
| A field the consumer reads is gone | `Pet.status — petstore_api doesn't provide it, but petstore_web reads it` |
| A type changed | `Pet.weight — petstore_web reads it as string, but petstore_api provides integer` |
| Null where it isn't accepted | `Pet.owner — petstore_web doesn't accept null, but petstore_api may provide null` |
| Required on one side, optional on the other | `Pet.name — petstore_web requires it, but petstore_api only sometimes provides it` |
| An enum value disappeared | `Pet.status — petstore_web reads "sold", but petstore_api doesn't provide it` |
| An endpoint was removed | `petstore_api removed GET /pets/*, but petstore_web still calls it` |
| A response code changed | `petstore_web reads response 200, but petstore_api answers only 204` |
| The provider isn't deployed there | `petstore_web calls GET /pets/*, but petstore_api is not deployed in production` |
| A GraphQL field is missing | `petstore_web calls query pet, but petstore_api doesn't provide it` |

It checks both directions: a consumer can't read what the provider doesn't send, and a provider can't drop what a consumer still reads.

## Gate the deploy in CI

```yaml
steps:
  - uses: actions/checkout@v4
  - run: curl -sSfL https://raw.githubusercontent.com/bidirekt/cli/v0.10.0/install.sh | sudo sh -s -- -b /usr/local/bin v0.10.0
  - run: bidirekt publish --participant petstore_api --version ${{ github.sha }}
  - run: bidirekt can-i-deploy petstore_api --version ${{ github.sha }} --environment production
  - run: ./deploy.sh
  - run: bidirekt record-deployment petstore_api --version ${{ github.sha }} --environment production
```

The job sets `BIDIREKT_BROKER_URL` and `BIDIREKT_API_KEY`. When the answer is no, `can-i-deploy` exits `1` and the deploy never runs.

## Instead of end-to-end tests

| | End-to-end tests | Bidirekt |
|---|---|---|
| What has to run | Every service, a database, seed data | Nothing: one contract file per service |
| How long | Minutes, often flaky | Seconds, same answer every time |
| When it fails | A timeout or a 500 somewhere | The field, the side and the fix for each side |
| When you find out | After deploying to a shared environment | Before the deploy, as a CI gate |

## Run the broker

The broker ships as the Docker image `ghcr.io/bidirekt/broker` and needs one Postgres database. To try it on your machine, the `docker-compose.yaml` in this repository starts Postgres and the broker on `localhost:8080`. In an empty folder:

```sh
curl -O https://raw.githubusercontent.com/bidirekt/bidirekt/main/docker-compose.yaml
docker compose up -d
curl -s http://localhost:8080/livez
```

Open http://localhost:8080 to create the admin. It also runs with Homebrew or as a binary; production, configuration and the health check are in [Run the broker](https://bidirekt.com/docs/start/run-the-broker/).

Rather not run a server? A hosted broker, run by us, is coming: [get notified](https://bidirekt.com/pricing/).

## The Bidirekt repositories

| Repository | What it is |
|---|---|
| [bidirekt](https://github.com/bidirekt/bidirekt) | The broker (this repository) |
| [cli](https://github.com/bidirekt/cli) | The `bidirekt` command: publish, can-i-deploy, record-deployment |
| [typescript-sdk](https://github.com/bidirekt/typescript-sdk), [php-sdk](https://github.com/bidirekt/php-sdk), [go-sdk](https://github.com/bidirekt/go-sdk) | Generate the contract from your code |
| [petstore-example](https://github.com/bidirekt/petstore-example) | The demo |
| [homebrew-tap](https://github.com/bidirekt/homebrew-tap) | `brew install` for the CLI and the broker |

## Development

See [CONTRIBUTING.md](CONTRIBUTING.md) for issues, pull requests, the CLA and security reports. Point Git at the repository's hooks once:

```sh
git config core.hooksPath .githooks
```

The `pre-push` hook runs the same gates as CI (`gofmt`, `go vet`, `golangci-lint`, `go-arch-lint`, `go test`, the CLA tests, `govulncheck`) before every push.

The tests need Docker: the integration and migrator tests start Postgres with testcontainers.

## License

Source-available under the [Business Source License 1.1](LICENSE) — the same
license HashiCorp and MariaDB use.

In plain terms: read, copy, modify and self-host it for any purpose, commercial
work included. The one thing you may not do is offer it — or something
substantially like it — to others as a competing commercial product or service.
Every version turns into plain Apache License 2.0 four years after its release.

Need a competing use? A commercial license is available:
alefaraujocastelo@gmail.com
