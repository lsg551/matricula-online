# matricula-online

Scraper for [data.matricula-online.eu](https://data.matricula-online.eu). Can
be used as a command line application (CLI) as well as a Go library.

Both allow to do basic tasks like downloading images of church registers,
scraping parish metadata or indexing all available parishes and church
registers on Matricula Online. The CLI also supports automated backups that
regularly check for new parishes/church registers and download them.

> [!WARNING]
>
> matricula-online is currently in a early development phase with prereleases
> only. Expect bugs and breaking changes.

## Installation

#### GitHub Releases

Pre-compiled binaries are available for Linux, macOS and Windows and attached
to each [release](https://github.com/lsg551/matricula-online/releases).
Download the specific binary for your OS/architecture, unpack and run it.

<!--

#### Installer Script

The easiest way to install the CLI is using the installer script, which
automatically downloads the correct binary.

**Linux, macOS**:

```bash
curl -fsSL https://raw.githubusercontent.com/lsg551/matricula-online/main/install.sh | bash
```

**Windows**:

```powershell
irm https://raw.githubusercontent.com/lsg551/matricula-online/main/install.ps1 | iex
```
-->

#### Other Installation Methods

<details><summary>Install via <code>go install</code></summary>

If you have Go installed, you can also install the latest version:

```bash
go install github.com/lsg551/matricula-online/cmd/matricula@latest
```

(Or specify a version with the `@v0.1.0` syntax.)

This will install the binary into your `$(go env GOPATH)/bin` directory, which may not
necessarily be in your `$PATH`.

</details>

<details><summary>Build from source</summary>

Prerequisites:

- Git
- Go (the minimum version is specified in [go.mod](./go.mod))
- [`just`](https://github.com/casey/just)

Clone the repository and run the `justfile`'s build recipe to compile the binary
for your OS and architecture.

```bash
git clone https://github.com/lsg551/matricula-online.git && cd matricula-online

# (optional) the `main` branch may be unstable, so you might want to switch to
# a specific release first, for example v0.1.0
git tag -l
git checkout v0.1.0

# run the justfile's build recipe to compile the
# binary for your OS and architecture and test it
just
./matricula --version

# (optional) move the binary to a directory in your PATH for easier usage,
# for example:
sudo install -m 755 matricula /usr/local/bin/
```

This example is for UNIX-like systems, but the process is similar for Windows.
Have a look at the [justfile](./justfile)'s `build` recipe, which is just a
simple `go build` command with flags (that can safely be omitted).

</details>

## Usage Example

If you just want to scrape some images from church registers, simply open the
parish's main page on Matricula Online, for example
[Alpen, Münster, Germany](https://data.matricula-online.eu/en/deutschland/muenster/alpen-st-ulrich/),
pick one of the available church registers and open it in the web viewer. Copy the URL
from your browser's address bar and run:

```bash
matricula get https://data.matricula-online.eu/en/deutschland/muenster/alpen-st-ulrich/KB001a_2/?pg=1
```

This will download all images of the church register
[`KB001a_2`](https://data.matricula-online.eu/en/deutschland/muenster/alpen-st-ulrich/KB001a_2/?pg=1)
to a new folder in your current working directory.

You can also download the parish's metadata, list parishes and church registers
or create automated backups. <!--See the [documentation](https://lsg551.github.io/matricula-online)
for more examples.-->

## Go library

The same functionality used by the command line application is available as a
Go module. Install via `go get`:

```bash
go get github.com/lsg551/matricula-online
```

Here's quick start example for using the library in your own Go code:

```go
package main

import (
    "context"
    "fmt"

    // imports as 'matricula'
    "github.com/lsg551/matricula-online"
)

func main() {
    scraper := matricula.NewScraper()

    url := "https://data.matricula-online.eu/en/deutschland/muenster/alpen-st-ulrich"

    parish, err := scraper.Parish(context.Background(), url)
    if err != nil {
        panic(err)
    }

    fmt.Printf("Parish: %s\n", parish.Name)
    fmt.Printf("Available church registers: %d\n", len(parish.ChurchRegisters))
}
```

<!--Documentation and examples are available in the
[docs](https://lsg551.github.io/matricula-online) and on
[pkg.go.dev](https://pkg.go.dev/github.com/lsg551/matricula-online).-->

<!--
## Documentation

For more extensive documentation, examples and how the commands can be combined
to achieve more complex tasks, please refer to the project's
[documentation](https://lsg551.github.io/matricula-online/).-->

## License

`matricula-online` is licensed under the terms of the GPL v3 license. See the
[LICENSE](LICENSE) file for details.

This project descends from
[`matricula-online-scraper`](https://github.com/lsg551/matricula-online-scraper)
, which originates in March 2024 and was deprecated in favor of this
re-implementation.

It is not affiliated with
[Matricula Online](https://data.matricula-online.eu/de/)
or the publishing organisation.
The materials downloaded via this tool are licensed under their respective
licenses, which can be found on the Matricula Online website:
[Terms of Use](https://data.matricula-online.eu/en/nutzungsbedingungen/).
