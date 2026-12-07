# Testing of package `extract`

This directory (mostly) contains the test fixtures and golden files for the
`extract` package.

---

Package `extract` is *the* interface between Matricula Online and this scraper.
It takes the downloaded HTML and returns useful data from it. It is therefore
crucial to test it thoroughfully and make sure edge cases, regressions, or
upstream drifts in HTML structure are handled (or at least detected).

Each of the aforementioned goals requires different testing strategies, which
are (partially) described in this document.

## Fixtures & Goldens

Unit tests for this package usually look like: *Given some HTML, does it
correctly parse and extract data?* This input is directly sourced from Matricula
Online, i.e. real data.

- ***fixtures***: The HTML, sourced from real Matricula Onlien pages; `*.html`
  files in this directory are automatically downloaded and saved to disk as-is.
- ***goldens***: *Once* the extractor functions parse those fixtures and
  write their own output to the `*.golden.json` files in this directory; they
  must be reviewed for correctness.
- [`manifest.json`](./manifest.json) is a hand-edited file that lists which
  fixtures to download, how to name and test them; it also enables automation of
  the fixture and goldens creation process.

The testing methodology is then: Verify they are correct (especially the
goldens) and commit fixtures and goldens to version control (i.e., git).

Subsequent test runs will ensure (assuming upstream HTML structure did not
change in the meantime) that no new bug / regression has been introduced.

To further automate this, to flags are used directly in
[`../golden_test.go`](../golden_test.go):

- `-update`: (re-)download HTML fixtures and write to disk (`*.html`)
- `-golden`: (re-)compute extracted data and write to disk (`*.golden.json`)

Examples can be taken from the justfile.

> [!CAUTION]
> The golden files MUST be **MANUALLY REVIEWED** for correctness. Otherwise all
> these tests are pointless.

## Contract Testing

Unfortunately, not all functions of the `extract` package can naively be tested
by fixtures and goldens. Some contain sentinal error paths etc.

These have dedicated, static tests in [`../contract_test.go`](../contract_test.go).

## Normal Unit Tests

Of course, everything else can and should be tested via normal unit/integration
tests if it can not be covered by fixtures / goldens / contracts.

## Detecting Drifts in HTML Structure

Matricula Online may change the HTML at any point of time, causing parsing to
fail. Implementation and test data would need to be updated accordingly.

A separate, build-tagged test checks the live pages and detects *structural*
drift (i.e. *"did the HTML change so that the extractors no longer parse it?"*).

Run it explicitly:

```bash
just detect-drift
```

It is also run nightly by the `.github/workflows/drift.yml` workflow, which, on
**certain structural drift**, writes `build/drift-report.md` containing the
failing fixture, extractor, golden file and root error, and opens a deduplicated
GitHub issue labelled `drift` with that report.

## Fixture / Golden Update Workflow

When upstream changes (or when adding a fixture), run:

1. **Refresh the HTML fixtures from upstream:**

   ```bash
   just update-testdata   # == go test ./extract -update
   ```

   This re-downloads every fixture listed in [`manifest.json`](./manifest.json)
   from its source URL into this directory. Afterwards, running the normal
   tests without regenerating goldens shows exactly which fixtures upstream
   changed (their golden comparison will fail).

2. **Regenerate the golden files from the (possibly refreshed) fixtures:**

   ```bash
   just regenerate-goldens   # == go test ./extract -golden
   ```

   This re-parses the local HTML fixtures and rewrites the `*.golden.json`
   files from the current parser output.

3. **Review the changes manually.** After `-update` and/or `-golden`, inspect
   the git diff of the fixtures and goldens and confirm it matches upstream.
   This manual step is what makes the goldens *trustworthy*! An un-reviewed
   golden (in particular the very first one generated) simply records whatever
   the parser currently produces and would otherwise be *self-referential*.

4. **Re-run the normal tests** (`go test ./extract`) to confirm everything is
   green again, then commit fixtures, goldens and any parser fixes together.

To add a new fixture: add an entry to [`manifest.json`](./manifest.json)
(including `"golden": true` and an `"extractor"` if it parses into data, or
leave it unset and add a contract case if it is a negative fixture), run
`just update-testdata` to download it, then `just regenerate-goldens` to generate
its golden, and review the result.

## Notes

- HTML may be malformed, e.g. see [`parish-reference-only.html:136`](./parish-reference-only.html):

  ```html
  <p "="">…</p>
  ```

  Parsers must expect and be able to handle this.
