# app-template-go

**The starting point of a Go REST API on IdPlatformKit**: the code, its Dockerfile, its `app.yaml`, and a CI that builds the image once and deploys it to your tenant's staging, then promotes the same image to prod.

It's a GitHub template repository: **Use this template** creates your app's repository. The portal's New app template will do it for you, configured (planned in [#24](https://github.com/idPlatformKit/Orchestrator/issues/24)).

```mermaid
flowchart LR
    P[Push to main] --> CI[ci: test, build the image once]
    CI --> PR1[PR on instances: apps/tenant-staging/app.yaml]
    PR1 -->|merge| S[staging]
    S --> PRO[promote: same spec, same digest]
    PRO --> PR2[PR on instances: apps/tenant-prod/app.yaml]
    PR2 -->|merge| PROD[prod]
```

## What's in it

| File | What |
|---|---|
| `main.go`, `server.go`, `postgres.go` | A small REST API: `GET /items`, `POST /items` (`{"name": "..."}`), stored in Postgres. Replace it with yours |
| `server_test.go` | Tests of the handlers, with a fake store: no database needed |
| `app.yaml` | What the app is, for the platform: a component `api` exposed over HTTPS, and a Postgres database `db` whose URL reaches the app as `DATABASE_URL` |
| `Dockerfile` | A static binary on distroless, numeric non-root user |
| `.github/workflows/ci.yaml` | Tests on every change; on `main`, builds and publishes `ghcr.io/<owner>/<repo>`, then opens the deployment pull request to staging |
| `.github/workflows/promote.yaml` | Run by hand: opens the pull request that deploys to prod what runs in staging |
| `.idpk/` | The scripts behind them: `render.sh` turns `app.yaml` into an `App`, `deploy.sh` opens the pull requests |

## The contract

The platform runs any image that follows it (see [the `App` API](https://github.com/idPlatformKit/Orchestrator/blob/main/docs/compositions/app.md#the-contract-every-app-follows)); this one does:

- configuration from environment variables (`DATABASE_URL`, `PORT`), JSON logs on stdout;
- `/healthz` (the process answers) and `/readyz` (it can serve: the database answers), used as liveness and readiness probes;
- graceful shutdown on `SIGTERM`;
- a numeric non-root user, without privileges: prod enforces Pod Security `restricted`.

## `app.yaml`

```yaml
name: app                 # the App's name: rename it
services:
  db: { type: postgres }
components:
  api:
    image: app            # the image built from ./Dockerfile
    port: 8080
    env:
      DATABASE_URL: ${services.db.url}
    expose: { path: / }
```

Everything but `name` is the spec of an [`App`](https://github.com/idPlatformKit/Orchestrator/blob/main/docs/compositions/app.md): the CI adds `images.app`, the image it built, by digest. The app is published at `https://<name>-<tenant>-<environment>.127.0.0.1.nip.io` on a local installation.

**Removing a service doesn't drop its data.** The platform keeps it until the `App` on the instances repository confirms it with the annotation `platform.idplatformkit.io/delete-services` ([Protecting the data](https://github.com/idPlatformKit/Orchestrator/blob/main/docs/compositions/app.md#protecting-the-data)).

## Setting it up

Once per installation (GitHub org), by an org owner:

1. **Create the deployer GitHub App**: the org's Settings → Developer settings → GitHub Apps → New GitHub App.
   - Name: for example `IdPlatformKit deployer (<org>)`. Homepage URL: your instances repository.
   - Webhook: uncheck **Active**.
   - Repository permissions: **Contents: Read and write**, **Pull requests: Read and write** (Metadata: read-only, added automatically).
   - Where can this GitHub App be installed: **Only on this account**.
2. On the App's page: note its **App ID**, then **Generate a private key** (a `.pem` file is downloaded).
3. **Install App** on the org, **Only select repositories**: the instances repository only.
4. In the org's Settings → Secrets and variables → Actions:
   - variables `IDPK_DEPLOY_APP_ID` (the App ID) and `IDPK_INSTANCES_REPO` (`<org>/<instances repository>`);
   - secret `IDPK_DEPLOY_APP_PRIVATE_KEY`: the content of the `.pem` file. Then delete the file.

Then, in each app's repository: the variable **`IDPK_TENANT`**, the tenant the app belongs to (Settings → Secrets and variables → Actions → Variables).

The CI uses short-lived tokens of that App, for the instances repository only: the pull requests are authored by the App, and name the commit and who pushed it. Nothing in this repository can change anything else.

## Deploying

- **Staging**: push to `main`. The ci workflow opens `Deploy <name> to <tenant>-staging` on the instances repository. Merging it deploys: Argo CD syncs the `App`, and the platform composes it. An older open deployment pull request of the same app is closed as superseded.
- **Prod**: Actions → promote → Run workflow. It reads the staging `App` on the instances repository's `main`, and opens `Deploy <name> to <tenant>-prod` with the same spec and the same image digest. Prod's own annotations are kept, and staging's aren't copied.

The tenant must run in the environment (`spec.environments` of `tenants/<tenant>.yaml` on the instances repository).

## Running it locally

```sh
docker run -d --name app-db -e POSTGRES_PASSWORD=dev -p 5432:5432 postgres:17
DATABASE_URL=postgres://postgres:dev@localhost:5432/postgres?sslmode=disable go run .
curl -X POST localhost:8080/items -d '{"name": "first"}'
curl localhost:8080/items
```

`idpk dev` will run the app's services from `app.yaml` for you ([#33](https://github.com/idPlatformKit/Orchestrator/issues/33)).

## License

[Apache 2.0](LICENSE)
