# Releasing

A release is a version tag. Pushing it runs `.github/workflows/release.yml`,
which publishes every channel at once:

| Channel | Built by | Published when |
| --- | --- | --- |
| GitHub release: archives for Linux, macOS and Windows (amd64, arm64), `checksums.txt` | GoReleaser | always |
| `ghcr.io/voidrab/gopdfrab` container image (linux/amd64, linux/arm64) | GoReleaser | always |
| Homebrew cask in `voidrab/homebrew-tap` | GoReleaser | `HOMEBREW_TAP_GITHUB_TOKEN` is set |
| Scoop manifest in `voidrab/scoop-bucket` | GoReleaser | `SCOOP_BUCKET_GITHUB_TOKEN` is set |
| winget manifest, as a pull request to `microsoft/winget-pkgs` | GoReleaser | `WINGET_GITHUB_TOKEN` is set, and the tag is not a pre-release |
| `gopdfrab-bin` in the AUR | GoReleaser | `AUR_SSH_KEY` is set, and the tag is not a pre-release |
| `gopdfrab` on npm (`npm/`) | `npm run build` | GoReleaser succeeded, in `voidrab/gopdfrab` only |
| GitHub Action copied to `voidrab/pdfa-action`, tagged `vX.Y.Z` and `vX` | the `action` job | `ACTION_REPO_TOKEN` is set, and the tag is not a pre-release |
| Website: browser validator rebuilt, release post drafted, in a pull request on `SudoStar/gopdfrab-landing` | that repository's `release-post.yml`, started by the `site` job | `LANDING_DISPATCH_TOKEN` is set, and the tag is not a pre-release |

A channel without its secret is still built, so the release shows that it
works; the job log says it was skipped. Re-running a failed release is safe:
npm skips a version that is already published, and the action tags are moved
rather than created twice. `.github/workflows/packaging.yml`
builds all of them on every pull request that touches them, without
publishing.

## Cutting a release

1. Move the `[Unreleased]` entries in `CHANGELOG.md` under a new version
   heading with today's date, and merge that to `main`.
2. Tag the merge commit and push the tag:

   ```bash
   git tag -a v1.8.0 -m "gopdfrab 1.8.0"
   git push origin v1.8.0
   ```

3. Watch the Release workflow. When it is green, the release page lists the
   archives, and `go install github.com/voidrab/gopdfrab/cmd/gopdfrab@v1.8.0`,
   `gopdfrab version` prints `v1.8.0`.
4. Within a day, the landing page's *Release post* workflow opens a pull
   request in `SudoStar/gopdfrab-landing` with the browser validator rebuilt
   from the release and, for a new minor version, a blog post drafted from
   the changelog. Rewrite the post and merge it.

Push the tag with git rather than publishing a release on GitHub's web page:
the workflow writes the release itself, with GitHub's generated notes (the
merged pull requests since the last release). A release created on the web
first keeps the notes it was created with.

A tag with a hyphen (`v1.9.0-rc.1`) is a pre-release: GoReleaser marks the
GitHub release as one, the image gets no `latest` tag, npm publishes it under
the `next` dist-tag, and the Marketplace copy of the action is left alone.

The CLI takes its version from the build info, which Go stamps from the tag
when the tree is clean. That is why `dist/` is gitignored: a stray file in the
tree would make the version `v1.8.0+dirty`.

To try the configuration locally without publishing anything:

```bash
goreleaser check
goreleaser release --snapshot --clean --skip=docker
(cd npm && npm run build && npm test)
```

## One-time setup

Each channel needs a little setup before its first release. Until it is done,
that channel is skipped and the rest still publish.

**Container image.** After the first release, open the `gopdfrab` package
under the voidrab organisation's Packages, set its visibility to public, and
link it to this repository if it is not linked already. Packages that GitHub
Actions creates start out private.

**Homebrew.** Create the public repository `voidrab/homebrew-tap` with a
README. Create a fine-grained personal access token with *Contents: read and
write* on that repository only, and store it in this repository's Actions
secrets as `HOMEBREW_TAP_GITHUB_TOKEN`. Users then run
`brew install --cask voidrab/tap/gopdfrab`.

**Scoop.** The same with the public repository `voidrab/scoop-bucket` and the
secret `SCOOP_BUCKET_GITHUB_TOKEN`. One token with access to both
repositories can serve as both secrets.

**winget.** Fork `microsoft/winget-pkgs` to `voidrab/winget-pkgs`. Create a
classic personal access token with the `public_repo` scope and store it as
`WINGET_GITHUB_TOKEN`. A fine-grained token does not work here, because it
cannot open a pull request in a repository its owner has no access to. The
first pull request asks its author to sign Microsoft's contributor licence
agreement, and each one is merged by Microsoft's reviewers, so a new version
appears some time after the release. Users then run
`winget install voidrab.gopdfrab`.

**AUR.** Create an account on [aur.archlinux.org](https://aur.archlinux.org)
and add the public half of a new SSH key made without a passphrase
(`ssh-keygen -t ed25519 -N "" -f aur_gopdfrab`). Store the private half as
`AUR_SSH_KEY`. The first push creates the `gopdfrab-bin` package. Users then
run, for example, `yay -S gopdfrab-bin`.

**npm.** The workflow publishes without a token, through npm's
[trusted publishing](https://docs.npmjs.com/trusted-publishers/). On
npmjs.com, open the settings of the `gopdfrab` package and add a trusted
publisher: GitHub Actions, organisation `voidrab`, repository `gopdfrab`,
workflow filename `release.yml`, no environment, with `npm publish` allowed.
Do this shortly before a release, because npm drops a publisher that has not
been used within 48 hours. npm checks the values only when the workflow
publishes. If that fails, correct them and re-run the `npm` job. Publishing uses
`--provenance`, so the npm page links each version to the workflow run that
built it.

**Marketplace action.** The Marketplace lists only an action whose metadata
is at the root of its repository, in a repository without workflow files. So
the action lives in `action/` here and the release copies it to
`voidrab/pdfa-action`:

1. Create the public repository `voidrab/pdfa-action` with a README.
2. Create a fine-grained token with *Contents: read and write* on it and
   store it as `ACTION_REPO_TOKEN`.
3. After the first release has filled the repository, open its release on
   GitHub, edit it, tick *Publish this Action to the GitHub Marketplace*, and
   accept the Marketplace agreement. Later releases are created by the
   workflow.

The READMEs show `voidrab/pdfa-action@v1`, which the `vX` tag keeps on the
newest release of that major version, so they need no edit per release. The
copy in `voidrab/pdfa-action` gets any `voidrab/gopdfrab/action@vX.Y.Z` in its
README rewritten to that form as well. The action also still works from this
repository as `voidrab/gopdfrab/action@vX.Y.Z`.

**Website.** The site's release-post workflow checks for a new release once a
day anyway. To start it as soon as a release is out, create a fine-grained
token with *Contents: read and write* on `SudoStar/gopdfrab-landing` only
(GitHub requires that permission for a repository dispatch) and store it as
`LANDING_DISPATCH_TOKEN`. The pull request it opens is the place to review the
drafted post; merging it to `main` deploys the site.
