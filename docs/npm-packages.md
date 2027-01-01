# Publishing the npm packages

For those who release Resotone. To use the packages in a site, read [client.md](client.md) or
[nuxt.md](nuxt.md).

Every release of Resotone publishes [`@resotone/client`](../packages/client) and
[`@resotone/nuxt`](../packages/nuxt) to npm with the same version number, also when a package has not
changed. **It is off until the repository variable `NPM_PUBLISH` is `true`.** Until then, the two jobs
below show as skipped in each release.

- [How it works](#how-it-works)
- [Try it without publishing](#try-it-without-publishing)
- [Turn it on](#turn-it-on)
- [When it fails](#when-it-fails)
- [A version that is wrong](#a-version-that-is-wrong)

## How it works

```mermaid
flowchart LR
  R[Release<br/>cuts the tag] --> I[Build release images]
  R -- "a tag, and NPM_PUBLISH is true" --> P[Pack the npm packages<br/>runs the build tools, can publish nothing]
  P -- "the packed files" --> U[Publish the npm packages<br/>installs nothing]
  U -- "a token from GitHub that lasts minutes" --> N[npm]
```

All of it is in `.github/workflows/semantic-release.yml`, and `scripts/npm-packages.mjs` does the work.

- The release and the images do not wait for npm. If npm is down, only the last job fails.
- There is no npm token to keep or to lose. npm trusts this workflow
  ([trusted publishing](https://docs.npmjs.com/trusted-publishers)), and each version shows the commit
  and the run it was made from.
- The version comes from the tag. It is `0.0.0` in the repository, and stays so.
- A package without a licence, or with `"private": true`, is refused before anything is published.

## Try it without publishing

You need Node.js 22 or later and pnpm, and no login. The pull request check **Packages** does the same:

```bash
cd packages && pnpm install --frozen-lockfile && cd ..
node scripts/npm-packages.mjs dry-run
```

It builds and packs both, checks the files and the metadata, and lists what npm would get. `not ready
to publish` names what is still to be chosen.

## Turn it on

Do the steps in this order. **Steps 4 to 6 must be done within 48 hours**: npm drops a trusted
publisher that has not published within 48 hours after it was made.

1. **Make the organisation**, before the names of the packages are public: whoever has it decides what
   people install. On [npmjs.com](https://www.npmjs.com), sign in with an account that has
   two-factor authentication. Choose your picture, **Add an Organization**, the name `resotone`, and
   **Unlimited public packages**, which is free.
2. **Choose the licence**, in a pull request that is not merged yet:
   - add its text as `packages/LICENSE`, which goes into both packages;
   - in `packages/client/package.json` and `packages/nuxt/package.json`, replace `"private": true` with
     `"license": "…"`, the licence's [SPDX name](https://spdx.org/licenses/);
   - change the texts that say the packages are not on npm. This finds them:
     `git grep -nE "not on npm yet|It is not published yet" -- README.md docs ':!docs/npm-packages.md'`.

   Its commit must be a `feat` or a `fix`, or step 6 makes no release.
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
   | Allowed actions | `npm publish`, which is not chosen by itself |

5. **Turn publishing on.** On GitHub, open the repository's **Settings**, **Secrets and variables**,
   **Actions**, the tab **Variables**, **New repository variable**: the name `NPM_PUBLISH`, the value `true`.
6. **Merge the pull request.** The release it makes publishes both packages. On npmjs.com, each should
   have the version of the release, and **Provenance** at the bottom of its page.
7. **Close the other way in.** On npmjs.com, for each package: **Settings**, **Publishing access**, **Require
   two-factor authentication and disallow tokens**. Trusted publishing still works.

To turn it off, delete the variable or give it another value. Do not rename `semantic-release.yml`, and do not
move the last job to another file, without a new trusted publisher.

## When it fails

The server's release is finished and is not affected. Open the run under **Actions**, **Semantic Release**,
and read the error.

| What it says | What to do |
|---|---|
| `npm does not answer`, `npm answered 5…`, or a network error | Wait until [npm works](https://status.npmjs.org), and run the job again. |
| `Nothing is published`, and a list | Correct what it lists. The next release publishes. |
| `ENEEDAUTH`, or `This command requires you to be logged in` | npm does not trust the run. Compare the fields in step 4. If more than 48 hours went by before the first release, delete the trusted publisher and make it again. Then run the job again. |
| `You cannot publish over the previously published versions` | npm got it a moment ago. Run the job again, and it is skipped. |
| `Cannot implicitly apply the "latest" tag` | A newer version is on npm already. Leave it. |
| `'Packages' concluded` or `no check-run named 'Packages'` | The tests of the packages did not pass on the commit that was merged. Run that check again if it was the network, and then the job. If not, correct the fault. |
| The job **Pack the npm packages** fails | If it was the network, run that job again. If not, correct the fault. The next release publishes. |

To run a job again, point at **that job** in the list and choose the arrows beside it. **Re-run all jobs** does not
help: it starts with the release, which finds nothing new. You have 30 days. A version that npm has already is
skipped, so it is safe when only one of the packages got there.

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
