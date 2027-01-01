# Yandex Calendar for Mattermost

Stop being surprised by your own meetings.

This plugin connects a person's Yandex Calendar to Mattermost and sends them
two kinds of direct message:

- **A reminder** before each event starts, naming it, when it runs, where it
  is, and linking to the Telemost call if there is one. Each person chooses how
  many minutes ahead, from 0 to 60; anybody who doesn't choose gets the
  server's default, ten minutes unless an administrator changes it.
- **A daily summary**, once each morning, listing that day's events (skipped on days with none).

Connecting is one command. You run `/ya360 connect`, approve access on Yandex's
own consent screen, and the window closes. You never type a password or a token
into Mattermost, and you can disconnect at any time.

**The plugin only reads.** It never creates, changes or deletes anything in
anyone's calendar, and the only permission it asks for is to read calendar
events (`calendar:events.read`). See
[why it can be trusted to only read](docs/admin-setup.md#why-the-plugin-can-be-trusted-to-only-read).

## Commands

| Command | What it does |
|---|---|
| `/ya360 connect` | Connect your Yandex Calendar |
| `/ya360 disconnect` | Disconnect it and stop all messages |
| `/ya360 today` | List today's events |
| `/ya360 settings` | Show your current choices |
| `/ya360 reminders on\|off` | Turn reminders on or off |
| `/ya360 reminders <minutes>` | Choose how many minutes before each event reminders arrive, from 0 to 60 |
| `/ya360 reminders default` | Follow the server's default again |
| `/ya360 summary on\|off` | Turn the daily summary on or off |
| `/ya360 summary HH:MM` | Choose when the daily summary arrives |
| `/ya360 help` | List all of this |

## Installing it

Administrators: [docs/admin-setup.md](docs/admin-setup.md). Register an
application at `oauth.yandex.ru` and paste two values into the System Console,
which takes about five minutes. Then wait for Yandex to approve the application
for its calendar API, which is in early access.

## Building it

```sh
make build   # compile for this machine — the one to run while working
make test    # the whole suite
make check   # vet and formatting
make release # every platform, then the installable bundle in dist/
```

`make build` is deliberately the default working target: cross-compiling all
five platforms the manifest declares takes minutes and answers nothing you do
not already know from `make build` and `make test`.

### In a container

[`.devcontainer/`](.devcontainer/) is the whole environment, not just a
toolchain: it composes the Go workspace together with a Mattermost 11 server
and its database, so opening the repo gives you somewhere to deploy the plugin
and watch it run.

Open the repo in VS Code and choose **Reopen in Container**, or use the
[devcontainer CLI](https://github.com/devcontainers/cli):

```sh
devcontainer up --workspace-folder .
devcontainer exec --workspace-folder . make dev-admin   # first system admin
devcontainer exec --workspace-folder . make deploy      # build, upload, enable
devcontainer exec --workspace-folder . make test
```

Nothing needs configuring first — every setting has a working default.
Mattermost is forwarded to port 8065. It wants about 2 GB of memory across the
containers.

The image tracks the `go` directive in `go.mod`, and `GOTOOLCHAIN` is left on
`auto`, so the exact patch release go.mod asks for is what compiles the plugin
whatever the image ships. The editor is configured to format with `gofmt` and
nothing else, because `make check` fails on any file `gofmt` would rewrite.

The server half can also run on its own, on a machine that never opens the dev
container — see [`dev/README.md`](dev/README.md). `make deploy` talks HTTP and
takes `MM_SERVER_URL`, so building here and deploying there is an ordinary
thing to do.

It is a development server: plain HTTP, an admin socket in the container,
signature checks off, a default database password. `dev/README.md` says what
that means and where not to put it.

The setting that matters most is `MM_SITE_URL`. The plugin builds its OAuth
redirect from it. If that isn't exactly what the application has registered,
Yandex sends the browser to the application's first registered redirect
instead, so getting it wrong produces a connect flow that works until its very
last step.

## How it is put together

Events come from Yandex's REST calendar API, which is in early access. It
returns each occurrence of a recurring Event as its own item, with moved and
cancelled occurrences already applied, so nothing on this side works out a
recurrence rule. Why the plugin moved off CalDAV is in
[ADR 0002](docs/adr/0002-rest-api-replaces-caldav.md).

| Package | What it is responsible for |
|---|---|
| `server/internal/calendarapi` | Reading a window of a person's Events from the REST API, every page of it, and keeping only the Events they organise or are invited to. Read-only by construction: it has no method that writes. |
| `server/internal/calendar` | The domain: an Event as stored, an Occurrence as experienced. |
| `server/sync.go` | The event source, which is the one place the transport is chosen, and each person's cached window of occurrences, re-read in full on every poll. |
| `server/deliver.go` | Deciding which reminders and summaries are due. |
| `server/render.go` | Turning occurrences into messages, in the reader's own timezone. |
| `server/store.go` | Connections, settings and everything else that is remembered. |

### The CalDAV fallback

The CalDAV path is still in the tree, compiled and tested, but not wired in.
It is kept in case early access goes badly.

| Package | What it is responsible for |
|---|---|
| `server/caldav_source.go` | The CalDAV event source: discovery, querying each collection, and expanding what comes back. |
| `server/internal/caldav` | Speaking the protocol. Read-only by construction: it refuses any HTTP method that is not a read. |
| `server/internal/calendar` | Also reads iCalendar into Events, which only this path needs. |
| `server/internal/recurrence` | Turning Events into Occurrences. A pure function: no network, no storage, no dependency on the rest of the plugin. |

Over CalDAV, recurrence has to be expanded on the plugin's side because
[Yandex accepts a request to expand it and silently ignores it](docs/research/caldav-probe-findings.md).
That is why `server/internal/recurrence` has the densest tests.

### Switching back to CalDAV

1. Set the plugin's `readEvents` to `readFromCalDAV` when the plugin
   activates. That one assignment is the whole switch.
2. Put the consent scope back to the write-capable `calendar:all`, because
   CalDAV refuses every narrower scope, and the REST API's
   `calendar:events.read` doesn't open it. See
   [ADR 0001](docs/adr/0001-oauth-consent-for-connections.md) and the setup
   guide.
3. Release.

Every existing Connection then has to be consented again under the broader
scope. Reminders already sent are not sent again, because both paths identify
an occurrence the same way.

## How it is tested

There are exactly two substitution points, and the clock is a parameter rather
than an interface.

- **Below the wire**: a [fake of the REST calendar API](server/internal/fakecalendarapi).
  Tests still describe calendars as iCalendar objects in named calendars. The
  fake answers the way the API does: one item per occurrence, declined Events
  left out, Watched Events marked as such, and the whole list paged.
- **Above the plugin**: the standard Mattermost plugin test mock. Assertions
  are made on the posts that were created.

Everything in between is the real implementation: the request, paging, reading
each item, deciding which Events are the person's, scheduling and rendering. A
test says *given this calendar and this wall-clock time, these messages are
sent, with this content*. No test reaches into intermediate state or names an
internal function, so a refactor that preserves behaviour breaks nothing.

The CalDAV fallback is tested the same way. A few end-to-end tests switch the
event source to CalDAV and run against a [fake CalDAV server](server/internal/fakecaldav)
that serves the shapes a real account returned during probing, quirks included.
Recurrence expansion is tested directly, with no substitution of any kind.

```sh
go test ./...
```

## What is deliberately not here

- **Writing to calendars, including responding to invitations.** The plugin
  only reads. See [ADR 0003](docs/adr/0003-read-only-by-design.md).
- **Status and do-not-disturb synchronisation.** It would need much more
  frequent polling, and it changes a person's presence rather than just
  telling them something.
- **Shared calendars posted to a channel.** A person's own Events on a shared
  calendar are already included. Posting a team calendar into a channel is a
  separate, smaller feature.
- **Provisioning without per-person consent** through a Yandex 360 service
  application. See [ADR 0001](docs/adr/0001-oauth-consent-for-connections.md).
- **Several reminders per event, or Yandex's own per-event notification
  settings.** Each person has one Lead Time for all their events.
- **Tasks, free/busy, and resource or room calendars.** Tasks are filtered
  out, and nothing else is read.
- **A calendar view inside Mattermost.** The plugin sends messages; it does not
  display a calendar.
- **Localisation.** English only for now. Most likely users speak Russian, so
  this is worth revisiting.

## Documents worth reading before changing anything

- [CONTEXT.md](CONTEXT.md) — what the words mean here, and which ones to avoid.
- [docs/adr/0001](docs/adr/0001-oauth-consent-for-connections.md) — why OAuth
  consent rather than app passwords.
- [docs/adr/0002](docs/adr/0002-rest-api-replaces-caldav.md) — why Events are
  read over the REST API, and why CalDAV is kept.
- [docs/adr/0003](docs/adr/0003-read-only-by-design.md) — why the plugin never
  writes to a calendar.
- [docs/research/caldav-probe-findings.md](docs/research/caldav-probe-findings.md)
  — four probes of CalDAV against a live account. Two of them overturned conclusions
  reached from documentation alone; several decisions in this codebase only
  make sense once you have read it.
- [docs/research/rest-api-spike.md](docs/research/rest-api-spike.md) — the
  search for a REST API before early access, since superseded by ADR 0002.
