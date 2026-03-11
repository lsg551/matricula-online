VERSION = $(shell git describe --tags --abbrev=0 2> /dev/null || echo "n/a")
COMMIT = $(shell git rev-parse --short HEAD)
DATE = $(shell date -u +'%Y-%m-%dT%H:%M:%SZ')
LINKER_FLAGS = -X 'github.com/lsg551/matricula-online/internal/config.Version=$(VERSION)' -X 'github.com/lsg551/matricula-online/internal/config.Revision=$(COMMIT)' -X 'github.com/lsg551/matricula-online/internal/config.BuildDate=$(DATE)'
LDFLAGS = -ldflags "$(LINKER_FLAGS)"

all: matricula

help:	## Show this help and exit.
	@egrep -h '\s##\s' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "\033[36m  %-30s\033[0m %s\n", $$1, $$2}'

.PHONY: matricula
matricula: LDFLAGS = -ldflags "-s -w $(LINKER_FLAGS)"
matricula:	## Build an optimised matricula binary for the local OS/ARCH
	CGO_ENABLED=0 go build -o matricula $(LDFLAGS) ./cmd

.PHONY: dev
dev: 	## Build the development matricula binary for the local OS/ARCH
	CGO_ENABLED=0 go build -o matricula $(LDFLAGS) ./cmd
	