VERSION = $(shell git describe --tags --abbrev=0 2> /dev/null || echo "n/a")
COMMIT = $(shell git rev-parse --short HEAD)
DATE = $(shell date -u +'%Y-%m-%dT%H:%M:%SZ')
LINKER_FLAGS = -X 'github.com/lsg551/matricula-online/internal/config.Version=$(VERSION)' -X 'github.com/lsg551/matricula-online/internal/config.Revision=$(COMMIT)' -X 'github.com/lsg551/matricula-online/internal/config.BuildDate=$(DATE)'
LDFLAGS = -ldflags "$(LINKER_FLAGS)"
TOOLS_MOD = -modfile=tools.mod
# Build tags that should be included in lint/vet runs.
# Pass them here so they are vetted on every run.
VET_TAGS = drift,experimental


all: matricula

help:	## Show this help and exit.
	@egrep -h '\s##\s' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "\033[36m  %-30s\033[0m %s\n", $$1, $$2}'

.PHONY: matricula
matricula: LDFLAGS = -ldflags "-s -w $(LINKER_FLAGS)"
matricula:	## Build an optimised matricula binary for the local OS/ARCH
	CGO_ENABLED=0 go build -o matricula $(LDFLAGS) ./cmd

.PHONY: dev
dev: 	## Build the development matricula binary for the local OS/ARCH
	CGO_ENABLED=0 go build -o matricula $(LDFLAGS) -tags=experimental ./cmd

.PHONY: fmt lint
fmt: 	## Format all Go sources with gofmt (writes back).
	gofmt -w -s .

lint: 	## Run the same checks as CI: gofmt diff, go vet, govulncheck, gosec, golangci-lint.
	@fail=0; \
	printf '\n========================================\n  gofmt -d (diff check)\n========================================\n'; \
	gofmt -d -e -s . || fail=1; \
	printf '\n========================================\n  go vet\n========================================\n'; \
	go vet -tags=$(VET_TAGS) ./... || fail=1; \
	printf '\n========================================\n  govulncheck\n========================================\n'; \
	go tool $(TOOLS_MOD) govulncheck ./... || fail=1; \
	printf '\n========================================\n  gosec\n========================================\n'; \
	go tool $(TOOLS_MOD) gosec -conf=gosec.json -quiet ./... || fail=1; \
	printf '\n========================================\n  golangci-lint\n========================================\n'; \
	go tool $(TOOLS_MOD) golangci-lint run ./... || fail=1; \
	exit $$fail

.PHONY: test test-coverage coverage-report
test:	## Run unit tests
	go test -v ./...

test-coverage:	## Run unit tests and write a coverage profile
	go test -v -coverprofile=coverage.out ./...

# Use COVERAGE_FORMAT=md to print Markdown (useful in environments that can render it natively...)

coverage-report:	## Print a per-file coverage table from coverage.out
	@awk -v fmt="$${COVERAGE_FORMAT:-text}" 'BEGIN{FS="[ :]+"; if (fmt=="md") {print "| File | Coverage |"; print "|------|----------|"}} \
	  /^mode:/{next} \
	  {f=$$1; sub("github.com/lsg551/matricula-online/", "", f); t[f]+=$$(NF-1); if ($$NF>0) c[f]+=$$(NF-1)} \
	  END{for (f in t) if (t[f]>0) {C+=c[f]; T+=t[f]; \
	      if (fmt=="md") printf "| %s | %.1f%% |\n", f, 100*c[f]/t[f]; \
	      else printf "%-45s %7.1f%%\n", f, 100*c[f]/t[f]} \
	      if (fmt=="md") printf "| **Total** | **%.1f%%** |\n", 100*C/T; \
	      else printf "%-45s %7.1f%%\n", "TOTAL", 100*C/T}' coverage.out

.PHONY: update-testdata
update-testdata:	## Re-download the HTML test fixtures in manifest.json from matricula-online.eu
	go test ./extract -update -v

.PHONY: golden-testdata 
golden-testdata:	## Regenerate the golden files from the local HTML fixtures
	go test ./extract -golden -v

.PHONY: detect-drift
detect-drift:	## Check the live upstream pages for structural drift (network access required)
	go test -tags=drift ./extract -run TestDetectDrift

