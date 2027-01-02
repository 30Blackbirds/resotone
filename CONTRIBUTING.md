# Contributing to Resotone

Thanks for being here. Resotone is small and deliberate, so this document is mostly about
*how we argue about correctness* — that part is unusual and worth reading before you spend
an evening on a patch.

## Getting set up

```bash
go build ./...
go test -race ./...
```

The tenant-isolation cells need a real database and are behind a build tag, so
`go test ./...` never needs one:

```bash
docker run -d --name pg -p 5432:5432 -e POSTGRES_PASSWORD=postgres -e POSTGRES_USER=postgres postgres:16-alpine
RESONANS_TEST_DB_URL="postgres://postgres:postgres@127.0.0.1:5432/postgres?sslmode=disable" \
  go test -count=1 -tags=integration -v ./internal/persistence/...
```

They **fail** rather than skip when that variable is empty. A skipped test and a
passing one look identical on a check-run, and the only way to compile these is to
ask for them — so a missing database is a wiring mistake, not a reason to be quiet.

**CI runs them on every pull request:** the `Tenant isolation` job, against a real
Postgres, is a required check.

A full local check, matching CI:

```bash
go build ./... && go vet ./... && go test -race ./... && gofumpt -l . && golangci-lint run && gosec ./...
```

`golangci-lint` does not include `gosec`. Running only the former is green about a
different set of tools than CI uses, which is how a path-traversal finding once reached CI
from a locally-green branch.

Go version comes from `go.mod` and is pinned; don't bump it in a feature PR.

### Which test your change needs

- **A fix or a feature needs a unit, integration or API test**: the lowest layer that
  proves it. You do not need to write a browser test.
- **Only a change to a key flow needs a browser scenario.** The key flows are signing in,
  creating and publishing a page, building a page of components, writing its fields,
  finding pages by tag, mentioning a colleague in a comment and answering it, reviewing a page,
  seeing what changed on it and approving it, folders and the addresses that follow them,
  uploading a file, roles and access, deletion, and switching a field between one file and
  several.

Every acceptance criterion in a [user story](docs/user-stories/README.md) has an automated
test in CI on the same terms. A criterion marked `(E2E)` outside the key flows is proved at
a lower layer.

### Browser tests

A browser scenario is Gherkin in `studio/e2e/features`, tagged with the story and the
criterion (`@US-R007 @AC-2`). It runs on Playwright, with an accessibility check (axe) on
the screens that ask for one:

```bash
cd studio
pnpm exec playwright install chromium   # once
pnpm e2e                                # JUnit in test-results/junit.xml
```

`pnpm e2e` runs Chromium in the light and the dark theme, as a pull request does. Every
night CI runs `pnpm e2e:full`: Chromium, Firefox and WebKit, in both themes. A maintainer
also starts it by hand before a release (`gh workflow run ci-e2e.yml`). A night that does
not pass opens an issue. To run one project of the full set, install its browser and use
`pnpm e2e:full --project=firefox-dark`.

A scenario for something Studio does not do yet is tagged `@fail`: it is expected to fail,
and goes red when it passes, so the tag is removed with the gap. These run in Chromium only,
at night too. A gap is the same in every browser, and each one costs up to 15 seconds,
because it waits for something that is not there.

`pnpm e2e` starts the test stack itself (`scripts/e2e-stack.sh run`): Postgres, three API
installations (one with mail and single sign-on, one without, and one that requires a second
sign-in step) with the test fakes of
`cmd/resotone-e2efake`, and Studio for each, plus one Studio whose sign-in provider does not
answer. Postgres runs in Docker when Docker answers
and as a local `initdb`/`pg_ctl` cluster when it does not; `E2E_STACK_MODE=docker|process`
picks one. The ports are in `scripts/e2e-stack.env`. To keep a stack up between runs:

```bash
scripts/e2e-stack.sh up        # E2E_REBUILD_STUDIO=1 rebuilds Studio first
scripts/e2e-stack.sh status
scripts/e2e-stack.sh down
```

`pnpm e2e:coverage` fails when a criterion of a key flow has no scenario, or a scenario's
tags point at no criterion marked `(E2E)`. `studio/e2e/story-coverage.json` holds the
stories' directory and the key flows, as stories (`US-R010`), ranges (`US-R001..US-R007`)
and single criteria (`US-R289 @AC-4`). A key flow that is not built or not covered yet is
not in the file: add its criteria in the pull request that adds their scenarios.
`E2E_STORIES_DIR` points the check at another directory.

### The packages

`packages/` holds the npm packages for sites, in a pnpm workspace with its own lockfile. The unit
tests need nothing else. `pnpm test:packed` packs each package, installs the file in a new site and
uses it against the real server, so it also needs Go, `psql`, Chromium and a Postgres whose user may
create databases and roles. It makes one of each and drops them again:

```bash
docker run -d --name resotone-packages -p 127.0.0.1:5499:5432 -e POSTGRES_PASSWORD=ci postgres:16-alpine
cd packages
pnpm install --frozen-lockfile
pnpm typecheck && pnpm test
pnpm exec playwright-core install --only-shell chromium
RESONANS_TEST_DB_URL='postgres://postgres:ci@127.0.0.1:5499/postgres?sslmode=disable' pnpm test:packed
```

The `ts` and `vue` examples in the README of each package, `docs/client.md` and `docs/nuxt.md` are
part of that test: the first line of each names its file.

`node scripts/npm-packages.mjs dry-run` shows what a release would publish to npm, and needs no login
([how publishing works](docs/npm-packages.md)). `node --test scripts/npm-packages.test.mjs` tests what
it refuses.

**Getting started** in Studio shows how to make a site in Nuxt, Next.js, Astro and SvelteKit
(`studio/app/utils/siteSnippets.ts`). `pnpm test:starters` makes each of them with the commands and
the files shown there, builds it for production and uses it against the real server. It needs the
same as `pnpm test:packed`, and the network: it takes the newest version of each framework from npm.

```bash
export RESONANS_TEST_DB_URL='postgres://postgres:ci@127.0.0.1:5499/postgres?sslmode=disable'
pnpm test:starters                  # all four, about two minutes
STARTER=astro pnpm test:starters    # one of nuxt, next, astro and sveltekit
```

It does not run on a pull request, because a new version of a framework would stop work that has
nothing to do with it. Run it when you change those files or a package. `starter-sites.yml` runs it
every night, and by hand (`gh workflow run starter-sites.yml`). A night that does not pass opens an
issue. The log names the version of everything the site was made with.

`examples/nuxt-grundtone` is a starter site people copy. Its pure parts are tested with `pnpm test`
(`packages/starters/example`). `pnpm test:example` copies the folder, installs our package from its file,
runs the setup twice, builds the site and uses it against the real server and in Chromium, in less than
a minute. It needs the same as `pnpm test:starters`. `example-site.yml` runs it on a pull request that
touches the example, a package or the bridge, and every night.

## The one rule that is really ours

**A test that passes is not yet evidence.** Before you claim a guard works, break the
guard and watch the test fail. If it still passes, the test was measuring something else
and you have learned something more valuable than a green tick.

This is not a formality. A recent change added a check against path traversal and a test
that appeared to prove it; mutating the check showed the test never reached it, because
`path.Clean` had already absorbed the attack before the check ran. The test was green, the
reasoning was wrong, and only the mutation said so.

So, in a PR that adds or changes a guard, please say:

- **what you mutated**, and which test went red;
- **what you did not measure** — a green with an unstated denominator reads as broader than
  it is;
- and for a negative result ("X cannot happen"), a **positive control in the same run**, so
  we can tell an absence from a broken instrument.

Two related habits: prefer *provoking* a failure over observing its absence, and make a
fallback value illegal in normal operation, so that a guard failing back to the old
behaviour is loud instead of invisible.

## Commits and PRs

- **Conventional commits**, header at most 100 characters: `feat(media): …`, `fix(api): …`,
  `docs: …`. `commitlint` enforces this and the release tooling reads it, so the type
  decides the next version number.
- **Explain the why in the body.** What changed is in the diff. Why it was wrong before is
  not, and that is the part a reader needs in a year.
- 🔴 **If an operator has to DO something, put it in an `ACTION REQUIRED:` footer — not in
  the body.** The release notes generator renders only the subject line, so a body is
  dropped from the GitHub release and from `CHANGELOG.md`. Measured once the hard way:
  v1.18.3 fixed a password written in cleartext to the postgres container log, the
  instruction to recreate the container was in the body, and it reached **0** published
  surfaces — the only one carrying it needed a clone and a `git log` of that commit.
  Write it as a real footer, token then colon, or it is not a note and is still dropped:

  ```
  ACTION REQUIRED: recreate your postgres container with `docker compose down -v` and a
  new password. Upgrading the image does not remove it; the log already has it.
  ```

  It publishes under its own `### ACTION REQUIRED` heading, separate from
  `BREAKING CHANGES`, and `scripts/release_notes_guard.mjs` fails the release if that
  stops working. State the wrong inference explicitly, as above — "new image, same
  container, same log" is what a reader otherwise assumes.
- One coherent change per PR. Larger is fine; unrelated is not.
- Don't add lint suppressions to make CI pass. If a linter is wrong, say so in the PR and
  we will discuss it — a suppression that asserts "my validation is enough" is a claim
  substituted for a boundary.

## What we will probably say no to

- A second way to do something that already has a way.
- New required infrastructure — Redis, a queue, a search cluster. Postgres and a binary is
  a feature.
- Reading the tenant from anything other than a verified token, however convenient.
- Making a guard permissive by default "for developer experience". The permissive version
  usually shipped first and was removed for a reason; ask about the reason.
- Trusting a client-supplied MIME type or filename.

## Licensing of contributions

Resotone is [AGPL-3.0](LICENSE); the copyright is held by the authors of the work, not by
the company that publishes it — [NOTICE](NOTICE) explains why. Everything published here is,
and stays, AGPL-3.0, except the npm packages in `packages/` and the starter site in
`examples/nuxt-grundtone/`, which are [MIT](packages/LICENSE); that is not what the paragraph below is about.

**Outside contributions need a signed contributor licence agreement.** The agreement is
[legal/individual-cla.md](legal/individual-cla.md) (version `cla-2.0`). **No lawyer has
reviewed it** — we decided not to pay for one, and we would rather say that than imply
a review that has not happened. Read it before you sign; it is one page.

**What it changes.** Everything published here keeps its licence. The agreement adds two things,
and the second one is easy to leave out: 30blackbirds may additionally grant your contribution
under other terms, including proprietary ones, **and may transfer those rights onward to
another legal entity** — a group company, or a company in the same ownership — without asking
you again. If 30blackbirds becomes or forms a company, the agreement itself can move to that
company (clause 10). It is a **licence**, not an assignment: you keep your copyright.

Without it we hold the copyright only to what we wrote ourselves and cannot relicense or hand
on someone else's contribution without asking them. The transfer half is named because our own
first requirement list left it out: Ophavsretsloven § 56(2) gives no right to pass a licence
onward unless it is customary or clearly presupposed, so a grant that lists relicensing and
stops there ends at one company.

### 🔴 Before you sign: clause 8, in full

This is the clause a signer most needs to read **before** signing, so here it is, word for
word from the agreement:

> **8. Your personal data and the public record.** To record this agreement, 30blackbirds
> processes Your **GitHub username, Your GitHub numeric user ID, the date, and the
> version of this agreement You accepted**, held in a file in the Project's public
> repository. **We record no email address in that file.** Note that the commit You make
> carries whatever author identity Your own git configuration uses, which may include an
> email address; that is Your setting, not our record, and GitHub can supply a
> `noreply` address instead if You prefer.
>
> The purpose is to show who granted which rights. The basis is **Article 6(1)(b) GDPR**
> (this agreement is with You) and **6(1)(f)** (keeping the record as evidence). **The
> record is kept for as long as the Contribution is distributed, plus the general
> limitation period** — the evidence has to outlive what it proves.
>
> 🔴 **This record is public and permanent.** It is part of the repository's history, it
> is copied into every clone and fork, and **it cannot be removed.** We will refuse a
> request to erase it, because the record is what establishes that the Project may use
> and distribute Your Contribution (**Article 17(3)(e) GDPR**: processing necessary for
> the establishment, exercise or defence of legal claims). **You can ask us to correct an
> entry that is wrong**, and we will do so by adding a correcting entry rather than by
> rewriting history.

### How to sign

1. **Read [the agreement](legal/individual-cla.md), and clause 8 above.**
2. **Find your numeric GitHub user ID.** It does not change when you rename your account,
   which is why it is recorded:
   `gh api users/<your-username> --jq .id`, or open `https://api.github.com/users/<your-username>`
   and read `"id"`.
3. **Find the version you are accepting:** the short SHA of the last commit that changed the
   agreement — `git log -1 --format=%h -- legal/individual-cla.md` in a current clone.
4. **From your own GitHub account**, open a pull request that changes **only**
   [CLA.md](CLA.md), appending one line at the end of the table:

   ```
   | @your-username | 1234567 | 2026-10-28 | cla-2.0 (a1b2c3d) |
   ```

   Today's date, UTC. Your username as GitHub shows it.

   **Use this commit message**, also in GitHub's "Commit changes" dialog when you edit
   the file in the browser:

   ```
   docs(cla): sign as @your-username
   ```

   The repository requires [Conventional Commits](https://www.conventionalcommits.org/),
   and the `commitlint` check refuses any other message. The commit is your signature,
   so a wrong message cannot be fixed by someone else rewriting it: you would have to
   make the commit again.
5. **The `CLA` check verifies the line against the pull request itself**: the user ID and
   username must be the pull request author's, the version must be the current one and its
   SHA the commit that last changed the agreement, the file may only grow by your one line,
   and you must not have signed before. **A line added for someone else is refused** — the
   evidence is that you added it yourself.

Once that pull request is merged, the same check lets your code pull requests through.
**Issues, bug reports and discussion need no agreement.**

**Contributing work you made as part of your job, or work your employer could claim
rights in?** Open an issue before you sign — we need a separate agreement with your
employer: the [Corporate CLA](legal/corporate-cla.md). Your employer signs it, not you,
and the people it covers are listed in [legal/corporate-signatures.md](legal/corporate-signatures.md).

A CLA is a real cost to a project: plenty of capable people will not sign one, and we know
that. It is being adopted deliberately, not as boilerplate.

## Code of conduct

[CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md) applies everywhere in this project.
