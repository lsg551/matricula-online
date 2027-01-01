set shell := ["bash", "-cu"]

version := `git describe --tags --abbrev=0 2> /dev/null || echo "n/a"`
commit := `git rev-parse --short HEAD`
build_date := `date -u +'%Y-%m-%dT%H:%M:%SZ'`
linker_flags := "-X 'github.com/lsg551/matricula-online/internal/config.Version=" + version + "' -X 'github.com/lsg551/matricula-online/internal/config.Revision=" + commit + "' -X 'github.com/lsg551/matricula-online/internal/config.BuildDate=" + build_date + "'"
ldflags := "-ldflags \"" + linker_flags + "\""
tools_mod := "-modfile=tools.mod"
# Build tags that should be included in lint/vet runs.
# Pass them here so they are vetted on every run.
vet_tags := "drift,experimental"

[private]
default: build

# Build an optimised `matricula` binary for your OS
[group("build")]
build:
    CGO_ENABLED=0 go build -o matricula -ldflags "-s -w {{ linker_flags }}" ./cmd/matricula

# Build a development binary with `experimental` enabled for your OS
[group("build")]
dev:
    CGO_ENABLED=0 go build -o matricula {{ ldflags }} -tags=experimental ./cmd/matricula

# Run all static checks as CI does
[group("tools")]
check:
    #!/usr/bin/env bash
    set -u
    fail=0
    gofmt -d -e -s .                                       || fail=1
    go vet -tags={{ vet_tags }} ./...                      || fail=1
    go tool {{ tools_mod }} govulncheck ./...              || fail=1
    go tool {{ tools_mod }} golangci-lint run ./...        || fail=1
    just --fmt --check                                     || fail=1
    exit $fail

# Format sources source code
[group("tools")]
fmt:
    gofmt -w -s .
    just --fmt

# Remove build artefacts
[group("tools")]
clean:
    rm -f matricula coverage.out
    rm -rf dist

# Run unit tests
[group("test")]
test:
    go test -v ./...

# Run unit tests and write a coverage profile
[group("test")]
test-coverage:
    go test -v -coverprofile=coverage.out ./...

# Use `just coverage-report md` for Markdown (e.g. in renderable environments)
# Print a per-file coverage table from `coverage.out`
[group("test")]
coverage-report fmt="text":
    #!/usr/bin/env bash
    awk -v fmt="{{ fmt }}" 'BEGIN{FS="[ :]+"; if (fmt=="md") {print "| File | Coverage |"; print "|------|----------|"}} \
      /^mode:/{next} \
      {f=$1; sub("github.com/lsg551/matricula-online/", "", f); t[f]+=$(NF-1); if ($NF>0) c[f]+=$(NF-1)} \
      END{for (f in t) if (t[f]>0) {C+=c[f]; T+=t[f]; \
          if (fmt=="md") printf "| %s | %.1f%% |\n", f, 100*c[f]/t[f]; \
          else printf "%-45s %7.1f%%\n", f, 100*c[f]/t[f]} \
          if (fmt=="md") printf "| **Total** | **%.1f%%** |\n", 100*C/T; \
          else printf "%-45s %7.1f%%\n", "TOTAL", 100*C/T}' coverage.out

# Re-download HTML test fixtures in `manifest.json`
[confirm("Re-download all HTML test fixtures from matricula-online.eu?")]
[group("test")]
update-testdata:
    go test ./extract -update -v

# Regenerate the golden files from the local HTML fixtures
[confirm("Overwrite the golden files?")]
[group("test")]
regenerate-goldens:
    go test ./extract -golden -v

# Check the live upstream pages for structural drift (network required)
[group("test")]
detect-drift:
    go test -tags=drift ./extract -run TestDetectDrift
