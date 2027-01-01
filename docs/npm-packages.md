# Publishing the npm packages

For those who release Resotone. To use the packages in a site, read [client.md](client.md) or
[nuxt.md](nuxt.md).

A release of Resotone gives [`@resotone/client`](../packages/client) and [`@resotone/nuxt`](../packages/nuxt)
to npm when they have changed, with the release's version number. **npm keeps each version until a person
approves it.** So the packages skip the numbers of releases that did not change them.

**It is off until the repository variable `NPM_PUBLISH` is `true`.** Until then, the jobs below show as
skipped in each release.

- [How it works](#how-it-works)
- [Try it without publishing](#try-it-without-publishing)
- [Turn it on](#turn-it-on)
- [Approve a version](#approve-a-version)
- [When it fails](#when-it-fails)
- [A version that is wrong](#a-version-that-is-wrong)

## How it works

```mermaid
flowchart LR
  R[Release<br/>cuts the tag] --> I[Build release images]
  R -- "a tag, and NPM_PUBLISH is true" --> P[Pack the npm packages<br/>runs the build tools, can publish nothing]
  P -- "the packed files" --> U[Hand over for approval<br/>one job per package, installs nothing]
  U -- "only what has changed" --> W[Waits on npm]
  W -- "a person approves" --> N[Everybody can install it]
```

All of it is in `.github/workflows/semantic-release.yml`, and `scripts/npm-packages.mjs` does the work.

- The release and the images do not wait for npm. If npm is down, only the last job fails.
- There is no npm token to keep or to lose. npm trusts this workflow
  ([trusted publishing](https://docs.npmjs.com/trusted-publishers)), but only to hand over a version
  ([staged publishing](https://docs.npmjs.com/staged-publishing)). It cannot publish one.
- A package has changed when its packed files differ from the newest version on npm. The code of
  `@resotone/client` is built into `@resotone/nuxt`, so a change there can count for both.
- The version comes from the tag. It is `0.0.0` in the repository, and stays so.
- Both packages are MIT, unlike the rest of this repository. `packages/LICENSE` goes into them, and a package
  without a licence is refused before npm gets anything.

## Try it without publishing

You need Node.js 22 or later and pnpm, and no login. The pull request check **Packages** does the same:

```bash
cd packages && pnpm install --frozen-lockfile && cd ..
node scripts/npm-packages.mjs dry-run
```

It builds and packs both, checks the files and the metadata, and lists what npm would get.

## Turn it on

Do the steps in this order. **Steps 4 to 6 must be done within 48 hours**: npm drops a trusted
publisher that has not published within 48 hours after it was made.

1. **Make the organisation**, before the names of the packages are public: whoever has it decides what
   people install. On [npmjs.com](https://www.npmjs.com), sign in with an account that has
   two-factor authentication. Choose your picture, **Add an Organization**, the name `resotone`, and
   **Unlimited public packages**, which is free.
2. **Have the pull request ready**, with every check green, and do not merge it yet. Its title must begin with
   `feat` or `fix`, or step 6 makes no release.
3. **Publish a first version by hand**, as npm lets you choose a trusted publisher only for a package that
   exists. In a checkout of that pull request, after the install above:

   ```bash
   npm login
   node scripts/npm-packages.mjs pack 0.0.1 /tmp/resotone-npm
   node scripts/npm-packages.mjs publish 0.0.1 /tmp/resotone-npm
   npm logout
   ```

   npm opens the browser to sign in and to confirm.
4. **Choose the trusted publisher**, for each of the two packages. On npmjs.com, open the package,
   **Settings**, **Trusted Publisher**, **GitHub Actions**. npm does not check what you write until the
   first release, and capital letters count:

   | Field | Value |
   |---|---|
   | Organization or user | `30Blackbirds` |
   | Repository | `resotone` |
   | Workflow filename | `semantic-release.yml` |
   | Environment name | `release` |
   | Allowed actions | Leave `npm publish` and `npm dist-tag` **unticked**. `npm stage publish` is always allowed. |

5. **Turn publishing on.** On GitHub, open the repository's **Settings**, **Secrets and variables**,
   **Actions**, the tab **Variables**, **New repository variable**: the name `NPM_PUBLISH`, the value `true`.
6. **Merge the pull request**, and [approve](#approve-a-version) both versions the same day. npm does not say
   whether its 48 hours end when it gets the version or when you approve it. The first release hands over both
   packages, also when nothing has changed since `0.0.1`. Then see on npmjs.com that each has the version of
   the release, and **Provenance** at the bottom of its page.
7. **Close the other way in.** On npmjs.com, for each package: **Settings**, **Publishing access**, **Require
   two-factor authentication and disallow tokens**. Trusted publishing still works.

To turn it off, delete the variable or give it another value. Do not rename `semantic-release.yml`, and do not
move the last job to another file, without a new trusted publisher.

## Approve a version

npm may not tell you that a version waits, so look after each release that changed a package.

1. On GitHub, open **Actions**, **Semantic Release** and the run of the release. Its page says which versions
   wait, the SHASUM of each, and the files that are new, changed or removed since the newest version on npm.
2. **Do those files fit what we merged?** A file nobody can explain is a reason to stop.
3. On npmjs.com, open your account's **Staged Packages**. Compare the name, the version and the SHASUM.
4. Does all of it fit, and did you expect that release? Approve it, with your two-factor code.
5. If not, **reject it**. A version that no release of ours made means that somebody else can hand over
   versions: turn `NPM_PUBLISH` off, delete the trusted publisher, and find out how.

**The same SHASUM does not mean that the code is good.** It means that npm has the file our workflow made. If you
are in doubt, read the waiting version before you approve it. `npm stage list` shows its id:

```bash
npm stage list @resotone/client
npm stage download <stage-id>
```

If several versions of a package wait, approve the newest and reject the others.

## When it fails

The server's release is finished and is not affected. Open the run under **Actions**, **Semantic Release**,
and read the error.

| What it says | What to do |
|---|---|
| `npm does not answer`, `npm answered 5…`, or a network error | Wait until [npm works](https://status.npmjs.org), and run the job again. |
| `Nothing is published`, and a list | Correct what it lists. The next release publishes. |
| `ENEEDAUTH`, or `This command requires you to be logged in` | npm does not trust the run. Compare the fields in step 4. If more than 48 hours went by before the first release, delete the trusted publisher and make it again. Then run the job again. |
| `npm did not take …` | npm's own words are above it. If the job ran before, look under **Staged Packages**: the version may wait there already, and then nothing is wrong. |
| `npm has no …` | The first version is missing: step 3. |
| `It needs 11.15.0 or later` | The job got an old npm. Set a newer `node-version` in the job. |
| `Cannot implicitly apply the "latest" tag` | A newer version is on npm already. Leave it. |
| `'Packages' concluded` or `no check-run named 'Packages'` | The tests of the packages did not pass on the commit that was merged. Run that check again if it was the network, and then the job. If not, correct the fault. |
| The job **Pack the npm packages** fails | If it was the network, run that job again. If not, correct the fault. The next release publishes. |

To run a job again, point at **that job** in the list and choose the arrows beside it. **Re-run all jobs** does not
help: it starts with the release, which finds nothing new. You have 30 days. Each
package has its own job, so run only the one that failed.

A version that never came to npm does no harm: the next release brings both packages up to date.

## A version that is wrong

Release a correction first, so that `latest` is a good version. Then mark the wrong one. People who install it see the
message, and sites that have it keep working. Sign in with `npm login`, and do it for each package it concerns:

```bash
npm deprecate @resotone/client@1.2.3 "Use 1.2.4: pages in folders were not found."
```

An empty message (`""`) takes it back. Do not unpublish: it breaks the sites that use the version, npm allows it only
[in some cases](https://docs.npmjs.com/policies/unpublish), and the number can never be used again. If a version
holds a secret, change the secret first: others have copied the file.
