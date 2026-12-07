# Contributing

## 1. Installation

Ensure Go is installed and matches the minimum required version specified in
[go.mod](./go.mod).

As a non-contributor, you will have to create a fork and submit a Pull Request
(PR). You can either do this via GitHub's UI (easy), GitHub's CLI `gh` or
manually via git after cloning.

<details><summary>Option 2: via <code>gh</code></summary>
<p>
This creates the fork on GitHub and clones it locally:

```bash
gh repo fork lsg551/matricula-online --clone 
```

</p>
</details>

<details><summary>Option 3: via <code>git</code></summary>
<p>
This clones the original repository and renames the default remote ref:

```bash
git clone git@github.com:lsg551/matricula-online.git
cd matricula-online

git remote rename origin upstream
```

Now create an empty repository on GitHub and add it as the remote ref `origin`:

```bash
git remote add origin git@github.com:YOUR_USER/REPO.git
git push -u origin --all
git push origin --tags

# verfiy via
git remote -v
```

</p>
</details>

Create a dedicated, potentially nested branch like

```
feat/cli/add-xyz-command
fix/scraper/http-retry-xyz
...
```

via

```bash
git fetch upstream
git switch -c <branch> upstream/main
```

## 2. Making Changes

## 3. Building

[`just`](https://github.com/casey/just), or rather the `justfile`, provides
convenient recipes to quickly build the project locally for your OS/ARCH:

```bash
# optimized for production
just
just build # same as above

# or just for development, includes -tags=experimental
just dev
```

The `experimental` build tag includes non-production code.

## 4. Testing

All tests must pass. If you modified or added code, existing test cases must be
adapted or new ones implemented.

Then run:

```bash
go test -v ./...
```

Don't forget to lint (this mirrors CI exactly, and runs `gofmt` diff, `go vet`,
`govulncheck`, `gosec`, and `golangci-lint` in one go):

```bash
just check
```

`just check` runs the same static checks as the CI workflow and fails if any of
them fail. Tooling is fetched on demand via `go tool`, so no separate
installations are required.

## 5. Committing Changes

> [!NOTE]
> This repository requires signed commits! Before you need to rewrite your
> commit history, set this up in advance and sign commits.

- Commit messages must adhere to
  [Conventional Commits](https://www.conventionalcommits.org/en/v1.0.0/).
- Always provide a detailed commit message body describing *what* changed and
  specifically *why* this change was necessary (unless the commit is trivial).

```bash
git commit -S …
git push -u origin <branch>
```

Lastly, open a PR from `YOUR_USER/REPO:BRANCH` into `lsg551/matricula-online:main`.

And if you have used `gh` to create the fork:

```bash
gh pr create --base main --head BRANCH
```

## Release Workflow

The only requirement is that the `main` branch must be stable (except code not
compiled per `experimental` tag).

Whenever a new semver tag is pushed to `main`, a Goreleaser GitHub Actions
workflow automatically creates a release draft (that must be human-reviewed and
then released).

There are three tag tracks with different build configurations:

- `vX.Y.Z`: normal semver tag, nomrmal release
- `vX.Y.Z-rc.N`: a semver prerelease; goreleaser also marks the GiHub release
  as a prerelease (could also be `-alpha.*`, `-beta.*` or any semver-conform
  prerelease tag)
- `vX.Y.Z-experimental.*`: a pre-release that instructs goreleaser to compile
  with `-tags=experimental`

## Security

Regarding GitHub Actions and general supply chain, due to recent events...

- do NOT pin `latest`
- do NOT pin a (flaoting) tag like `v2` etc.
- DO pin the exact commit SHA

<details><summary>Additional Details</summary>
<p>
Tooling is pinned to exact commits to mitigate supply-chain attacks and keep
local and CI runs reproducible.

Locally, a dedicated Go module [tools.mod](./tools.mod) is used (to not pollute
the main one). Tools are installed and used via:

```bash
go get -tool -modfile=tools.mod <package>@<SHA>

go tool -modfile=tools.mod <package> <args>
```

</p>
</details>
