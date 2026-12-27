# ruruIDPCatalog

Product catalog of RuruIDP. A product is a ready-made tool (a whiteboard, a design tool, ...) that a
project owner installs in their project from the Catalog tab. RuruIDP reads this repository at
runtime, so adding or changing a product is a commit here, not a new build of the platform.

## Layout

```
products/<id>/product.yaml   one product
images/<name>/               an image built for the catalog (Dockerfile, VERSION, REVISION)
```

## A product

`products/<id>/product.yaml`, where `<id>` is also the `id` in the file.

```yaml
id: excalidraw
name: Excalidraw
category: Whiteboard
license: MIT
website: https://excalidraw.com
summary: One line shown on the card.
description: A paragraph shown in the details.
useCases:
  - What people use it for

data: Where the data lives.
access: How people reach it.
notes:
  - Things to know before installing.

params: []
actions: []
components:
  - role: Web application
    kind: custom
    image: excalidraw/excalidraw:latest
    port: 80
    resources:
      requests: { cpu: 10m, memory: 32Mi }
      limits: { cpu: 200m, memory: 128Mi }
```

The first component is the main one: it has no `suffix` and takes the public address chosen at
install. Every other component has a `suffix` and is named `<id>-<suffix>` in the project.

### Variants

A product can offer several variants. `data`, `access`, `notes`, `params`, `actions` and
`components` then move under each variant, and the person installing picks one.

```yaml
variants:
  - id: standard
    name: Standard
    summary: One line that tells the variants apart.
    components: [...]
  - id: collab
    name: Self-hosted collaboration
    summary: ...
    params: [...]
    components: [...]
```

### Components

| Field | Meaning |
|---|---|
| `suffix` | empty for the main component |
| `role` | what the component does, shown to the user |
| `kind` | `custom`, `database` or `cache` |
| `type` | `postgres`, `mysql`, `redis` for a database or a cache |
| `image`, `port` | image with a tag or a digest, container port |
| `nonRoot`, `uid` | run as this user instead of the image default |
| `resources` | cpu and memory requests and limits, all four required |
| `storage`, `storageMount` | volume size and where it is mounted |
| `command`, `args` | override the image entrypoint |
| `env` | public variables, may use the placeholders below |
| `secrets` | `VARIABLE: reference` generates one value per reference, shared by every variable that uses it. A value can also be a template: `"postgresql://app:{secret:db-password}@{svc:db}:5432/app"`. Templates may use `{param:<key>}`, passwords included; a template whose parameters are empty is left out |
| `extraPorts` | more ports on the component and its service: `- { name: smtp, port: 1025 }` |
| `health` | `{ type: tcp }` or `{ type: http, path: /healthz }`; without it the component counts as ready as soon as it starts |

Placeholders in `env`:

| Placeholder | Becomes |
|---|---|
| `{svc:<suffix>}` | cluster hostname of a component (`{svc:}` for the main one) |
| `{url:<suffix>}` | `https://<hostname>` when the component has a public hostname, its cluster URL otherwise |
| `{public}` | same as `{url:}` |
| `{mainPort}` | service port of the main component |
| `{param:<key>}` | value of a parameter; passwords are refused here |

### Parameters

Parameters build the install form.

| Type | Use |
|---|---|
| `text`, `email` | free value |
| `password` | never written to git or to a variable, only usable in an action; needs `minLen` of 8 or more |
| `secret` | a value from another service (client secret, private key); multi-line, up to 8192 characters; never generated, written to git or to a public variable, only usable in `secrets` and actions |
| `bool` | `on` and `off` give the text the placeholder becomes; needs a `default` |
| `size` | size of the volume of the component named in `volume` (`main` for the main one), in whole `Gi` |
| `hostname` | public hostname for the component named in `component`; `requiredWithAddress: true` makes it mandatory when the main component is public |

`required: true` refuses the install while the parameter is empty.

`group` places the field in the form: `connection` (values from the services the product connects to), `access`, `account`, `options` or `storage`. Parameters of the
`account` group are all-or-nothing.

### Actions

A command run once in a component after the install, retried until the component answers.

```yaml
actions:
  - label: Shown to the user after the install.
    component: backend
    needs: [admin_email, admin_password]
    command: [create-user, "{param:admin_email}", "{param:admin_password}"]
```

The action only runs when every parameter in `needs` has a value.

### Mail

A product that sends mail declares it once; the owner then picks a project SMTP account at install
(or later in the product block), or none.

```yaml
mail:
  help: Invitations and password resets.
  required: false
  component: ""
  env:
    MAIL_FROM: "{smtp:from-name} <{smtp:from}>"
  secrets:
    EMAIL_URL: "smtp+tls://{smtp:userinfo}@{smtp:host}:{smtp:port}"
  offEnv:
    EMAIL_URL: consolemail://
```

| Field | Meaning |
|---|---|
| `help` | shown above the account picker |
| `required` | the product cannot be installed without an account |
| `component` | suffix of the component that sends mail; the main one when empty |
| `env` | public variables set when an account is picked |
| `secrets` | secret variables set when an account is picked |
| `offEnv` | public variables set when no account is picked |

Placeholders, only inside `mail`:

| Placeholder | Value | Where |
|---|---|---|
| `{smtp:host}` | mail server hostname | env, secrets |
| `{smtp:port}` | submission port (STARTTLS) | env, secrets |
| `{smtp:tls-port}` | implicit TLS port | env, secrets |
| `{smtp:username}` | login of the account | env, secrets |
| `{smtp:from}` | sender address | env, secrets |
| `{smtp:from-name}` | sender name | env, secrets |
| `{smtp:password}` | password | secrets only |
| `{smtp:userinfo}` | `login:password`, escaped for a URL | secrets only |

The variables of `mail` must not also be set in the component's own `env` or `secrets`. A password
rotation or a change of account rewrites them and restarts the component.

### Shared instance

A product may also run once for the whole platform, with a team per project inside it. People sign
in with their platform account through the IDP's OpenID Connect provider; the platform creates the
teams and their members. Only products of the main catalog can offer it, and the product must be
able to keep projects apart by itself (teams, organizations or workspaces with their own members).

```yaml
shared:
  variant: shared
  summary: One Board for the platform, a team per project.
  params: { db_storage: 5Gi }
  quota: { cpu: "2", memory: 3Gi, storage: 10Gi }
  redirectPath: /auth/oidc/callback
  usePath: "/api/.+"
  sync:
    component: backend
    command: [python3, -c, "...", "{spec}"]
```

| Field | Meaning |
|---|---|
| `variant` | the variant deployed as the shared instance; it is not offered for installation and cannot be the first one |
| `summary` | shown on the card of the Catalog tab |
| `params` | values of the variant's parameters for the shared instance |
| `quota` | quota of the platform project `shared-<id>` that runs it |
| `redirectPath` | path of the product's OpenID Connect callback |
| `usePath` | regular expression of the request paths that mean someone uses it (successful requests only); an hour without one puts it to sleep |
| `sync.component` | suffix of the component the hook runs in, `main` for the main one |
| `sync.command` | the hook; `{spec}` becomes the JSON below |

The instance answers on `<id>.<platform domain>`. In the shared variant only, `env` may use
`{oidc:issuer}`, `{oidc:client-id}` and `{oidc:host}` (the provider's hostname), and a secret may be
exactly `{oidc:client-secret}`.

The hook runs every few minutes while the instance is awake, and must be idempotent. It gets:

```json
{
  "domain": "board.example.org",
  "users": [{"sub": "7", "email": "alice@example.org", "name": "alice", "admin": false}],
  "teams": [{"project": "demo", "id": "team id from the last answer, empty the first time", "subs": ["7"]}],
  "drop": ["ids of the teams of projects that left"],
  "state": {"whatever": "the hook returned last time"}
}
```

`users` lists the owners, co-owners and platform administrators of the joined projects that have an
email (the `sub` is their platform user id and never changes). Members of a team who are not in its
`subs` must be removed; people who are in no team any more should be blocked. The hook prints one line:

```
RURUIDP-SHARED {"teams": {"demo": "team id"}, "state": {...}}
```

The instance is removed, with its data, an hour after the last project leaves.

## Images

Use the upstream image whenever it works. When a product needs its own build, add
`images/<name>/` with a `Dockerfile` and a `VERSION` file (the upstream version, passed to the build
as the `VERSION` argument). A push to `main` builds it and publishes
`ghcr.io/rurueuh/catalog-<name>:<version>-<content>`, where `<content>` is the hash of the
`images/<name>` folder: any change gives a new tag and an unchanged folder is not rebuilt. After the
build, the workflow points every product that uses `catalog-<name>` at the new tag on `main`. On a pull
request, the `check-images` check builds the changed images without publishing them.

When the Dockerfile lives in another repository, put a `SOURCE` file next to `VERSION` instead of a
`Dockerfile`:

```
repo=https://github.com/rurueuh/diffkit.git
ref=<full commit sha>
dockerfile=docker/Dockerfile
```

The image is then built from that commit, with `dockerfile` relative to the repository root.
Changing `ref` gives a new tag.

## Versions and updates

The version shown for a product is the tag of its first component's image (`v1.34.1` and
`1.34.1-alpine` both show `1.34.1`). Set `version` on a product or a variant only when the tag says
nothing useful, such as `latest`.

Renovate, run by the platform every six hours, opens a pull request per product when an image has a
newer version, and one for the upstream `VERSION` of a built image. Once a pull request is merged,
projects that installed the product see "update available" in their Catalog tab.

## Checks

RuruIDP validates every product when it loads the catalog and skips the ones that fail, with the
reason in its logs. The other products keep working.

## License

MIT. Each product keeps the license of its upstream project.
