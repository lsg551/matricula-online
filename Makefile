VERSION = $(shell git describe --tags --abbrev=0 2> /dev/null || echo "n/a")
COMMIT = $(shell git rev-parse --short HEAD)
DATE = $(shell date -u +'%Y-%m-%dT%H:%M:%SZ')
LDFLAGS = -ldflags "-X 'matricula-online/internal/config.Version=$(VERSION)' -X 'matricula-online/internal/config.Commit=$(COMMIT)' -X 'matricula-online/internal/config.Date=$(DATE)'"


help:	## Show this help and exit.
	@egrep -h '\s##\s' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "\033[36m  %-30s\033[0m %s\n", $$1, $$2}'

.PHONY: matricula
matricula:	## Build matricula binary for the local OS/ARCH
	go build -o matricula $(LDFLAGS) main.go
