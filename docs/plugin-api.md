# FerrumNix plugin interface

A plugin is a separate program in its own container next to FerrumNix, never code inside the
core. FerrumNix signs users in, checks every request and passes it on; only FerrumNix is reachable
from outside. Without paired plugins nothing changes in FerrumNix.

The core side lives in FerrumNix (`internal/plugins`), the plugin side in this repository
(`sdk/ferrumnix`). Both must stay in step.

## Running a plugin

The plugin runs as another service in the compose file of FerrumNix, in the same network and
without a port of its own to the outside (see `docker-compose.ferrumtix.yml` in FerrumNix).
Environment:

| Variable | Meaning | Default |
|---|---|---|
| `FERRUMTIX_LISTEN` | Address the plugin listens on | `:8080` |
| `FERRUMTIX_DATA` | Data folder of the plugin (pairing, own data) | `/data` |
| `FERRUMNIX_URL` | Address of FerrumNix in the internal network, for the back channel | `http://ferrumnix:8080` |

## Pairing

1. Unpaired, the plugin writes a six digit pairing code to its log (valid 15 minutes). After ten wrong codes it
   accepts none for a minute.
2. An administrator enters the plugin address in FerrumNix under Settings, Plugins. FerrumNix
   fetches `GET /ferrumnix/manifest` and shows name, version and requested rights.
3. With the code, FerrumNix sends `POST /ferrumnix/pair` `{code, key, plugin, coreVersion, api}`.
   The key (32 bytes, base64) is the shared secret; FerrumNix stores it encrypted, the plugin in
   its data folder.
4. `POST /ferrumnix/unpair` (from the core) removes the pairing; the plugin shows a new code.

## Tokens

Every call in both directions carries a short-lived token: base64url JSON claims, a dot,
base64url HMAC-SHA256 over the claims with the shared key. Valid 60 seconds, with a random nonce
against replay.

| Direction | Header | `iss` | `aud` |
|---|---|---|---|
| Core to plugin | `X-FerrumNix-Token: <token>` | `ferrumnix` | plugin id |
| Plugin to core | `Authorization: FerrumNix <token>` | plugin id | `ferrumnix` |

For requests of an account the core adds `uid`, `user`, `admin`, `lang` and `rid` (request id).

## Manifest

`GET /ferrumnix/manifest` (no token) returns:

| Field | Meaning |
|---|---|
| `api` | Interface version (currently 1) |
| `id` | `^[a-z][a-z0-9-]{0,31}$`, not the id of a core module |
| `version`, `name` (text per language), `icon` | Shown in FerrumNix |
| `adminOnly` | Only for administrators |
| `networks` | `home` (only from allowed networks, default) or `any` |
| `permissions.secrets` | Credentials the plugin needs: `name`, `type` (`text`, `password`, `token`, `ssh-key`), `label` |
| `permissions.notify` | May send notifications |
| `permissions.outbound` | Where it connects to: `home`, `internet` (shown for consent) |
| `nav` | Rail entries: `path`, `label`, `icon` |
| `tiles` | Overview tiles: `id`, `kind` (`status-list`, `number`, `chart`, `facts`), `label`, `perDevice` (one tile per device, see Tiles) |
| `jobs` | Recurring jobs: `id`, `every` (at least `1m`), `label`, optionally `live` (at least `20s`): the shorter interval while someone has the overview with tiles of this plugin open |
| `notifications` | Texts per kind and language, with `{placeholders}` |
| `notificationKinds` | Optional, per kind of `notifications`: `label` (short name, shown where each account chooses which notifications it gets and where) and `level` (`info`, default, `success`, `warning`, `failure`) |
| `maxBody`, `timeoutSec` | Limits for passed requests. A download (`GET`, status 200, `Content-Disposition: attachment`) only has to start within `timeoutSec`; it then runs until it is done, the browser leaves or the plugin is switched off |
| `ui` | `module` (path), `sha256` of the module, `element` (custom element name) |

Texts are objects per language (`{"en": "...", "de": "..."}`); English is the fallback. A new
version that asks for more rights (new credentials, notify, outbound, other network rule, dropping
`adminOnly`) waits for approval by an administrator; until then the old manifest applies.

## Core to plugin

| Call | Purpose |
|---|---|
| `GET /ferrumnix/health` | Health check every minute; three failures mark the plugin unreachable |
| `POST /ferrumnix/jobs/{job}` | Start a job; answer at once, report later |
| `GET /<ui.module>` | The UI module; FerrumNix serves it only if its SHA-256 matches the approved manifest |
| `/api/...` | Requests of the UI, passed from `/api/x/<id>/...` |

Passed requests went through session, second factor, CSRF header, admin check and network rule
in the core. Cookies, `Authorization` and the CSRF header are removed, `Set-Cookie` of the plugin
does not reach the browser. Websockets are passed through for the same origin; the core closes them when the user signs out or the plugin is switched off. Every changing
request is logged by the core.

## Plugin to core (back channel)

Only directly from private addresses and with the plugin token, under `/plugin-api/`:

| Call | Purpose |
|---|---|
| `GET/PUT/DELETE /plugin-api/secrets/{name}` | Credentials, `name` from the manifest or `name:device` |
| `POST /plugin-api/notify` | `{kind, vars, link, users, admins}`; goes to the given accounts, or with `admins` to all administrators. Always shown in the bell, in the language of each account; each account chooses for itself whether this kind also arrives as push and on its other services |
| `PUT /plugin-api/tiles/{tile}` | Tile data, JSON up to 64 KB; with `perDevice` the name is `tile:device` |
| `DELETE /plugin-api/tiles/{tile}` | Remove a tile, for example of a device that is gone |
| `POST /plugin-api/audit` | `{requestId, userId, username, detail}` adds to the log |
| `POST /plugin-api/action` | `{action, ok, error, ms}`: the end of an action for the diagnostic log of FerrumNix. Kind and error code only (lower case letters, digits, `.`, `_`, `-`), never names, addresses or paths. Older versions answer 404 |
| `POST /plugin-api/jobs/{job}/result` | `{ok, message}` |
| `GET /plugin-api/busy` | `{busy, reason}`: whether a restart of FerrumNix would interrupt something right now, for example `backup`. Ask before a plugin updates FerrumNix itself |
| `GET /plugin-api/users` | Accounts with id, name, admin flag and language |

Credentials never leave FerrumNix towards the browser; each plugin only gets its own.

## User interface

The UI is an ES module defining a custom element, loaded from the own origin of FerrumNix (the
content security policy stays unchanged). FerrumNix sets two properties on the element:

- `ferrumnix`: `api(method, path, body)`, `get`, `post`, `wsUrl(path)`, `confirm`, `ask`,
  `choose`, `navigate(subpath)`, `errorText`, `lang`
- `path`: the sub path after `/x/<id>/`

Without shadow DOM the element inherits colours and controls of FerrumNix.

## Tiles

Data driven, drawn by FerrumNix:

- `status-list`: `{items: [{name, state, detail, link}]}`, state `ok`, `warning`, `error`, `running` or `unknown`
- `number`: `{value, unit, detail, level}`
- `chart`: `{points: [numbers], unit, max, detail}`
- `facts`: `{title, state, sub, link, rows: [{label, value, pct, state}]}`; `sub`, `label` and `value` are strings or texts per language, `pct` draws a bar

With `perDevice` a tile exists once per device the plugin has reported (`PUT .../tiles/server:nas`).
`title` is its name in the overview, and every account can show, hide and arrange it on its own. The
device is `[a-z0-9][a-z0-9_.-]*`, up to 63 characters.
