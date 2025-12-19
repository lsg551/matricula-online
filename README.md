# matricula-online

Inofficial CLI & scraper for [data.matricula-online.eu](https://data.matricula-online.eu).

## Features

- [ ] Download church registers (=images) from Matricula Online
- [ ] Download metadata for available parishes and their church registers
- [ ] Full Windows support
- [ ] Use the dedicated `backup` command to create a full backup of all
        available data, including automated sync tasks
- [ ] Integrations for sites not hosted on Matricula Online directly

## Installation

Pre-compiled binaries are available for Linux, macOS and Windows. You can find
the binaries attached to each release, for example the [latest release]().
Just download the specific binary for your OS and architecture, unpack it and
and execute it.

You can also use the installer script, which automatically downloads the correct
binary for your OS and architecture:

```bash
# UNIX (Linux, macOS, etc.)
curl -sSL https://raw.githubusercontent.com/lsg551/matricula-online/main/install.sh | bash -x

# Windows (open PowerShell as Administrator)
curl 
```

Now, just check that it was correctly installed into your PATH:

```bash
matricula --version
```


<details><summary>Or build from source</summary>

```bash
git clone https://github.com/lsg551/matricula-online.git
cd matricula-online

# run the Makefile's build target to compile the
# binary for your OS and architecture
make build

# test the binary
./matricula --version

# optionally, move the binary to a directory in your $PATH
mv matricula /usr/local/bin/
```

</details>

## Usage Example

If you just want to scrape some images from church registers, simply open the
parish's main page on Matricula Online, for example
[Alpen, Münster, Germany](https://data.matricula-online.eu/en/deutschland/muenster/alpen-st-ulrich/),
pick one of the available church registers and open it in the viewer. Copy the URL
from your browser's address bar and run:

```bash
matricula get https://data.matricula-online.eu/en/deutschland/muenster/alpen-st-ulrich/KB001a_2/?pg=1
```

This will download all images of the church register
[`KB001a_2`](httpsq://data.matricula-online.eu/en/deutschland/muenster/alpen-st-ulrich/KB001a_2/?pg=1)
and persist them in a new folder in your current working directory.

The application is not limited to downloading single church registers. You
could download entire parishes, or the entire data set hosted on Matricula
Online. More examples can be found in the
[documentation](https://lsg551.github.io/matricula-online/).

## Documentation

`matricula --help` gives you all available commands and options. `--help` can
also be called on subcommands, for example `matricula get --help`.
For more extensive documentation, examples and how the commands can be combined
to achieve more complex tasks, please refer to the [documentation](https://lsg551.github.io/matricula-online/).

## License

This project is licensed under the terms of the MIT license. See the
[LICENSE](LICENSE) file for details.
