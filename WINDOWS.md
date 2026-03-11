# Windows Compatibility

- [ ] Progress bar: [`schollz/progressbar`](https://github.com/schollz/progressbar)
      is "OS agnostic", though the output writer should be modified for Windows.
      PowerShell / CMD does not support ANSI escape codes.
    - Lipgloss seems to have some support for Windows by forcing ANSI:
      https://github.com/charmbracelet/lipgloss/blob/main/ansi_windows.go
- [ ] Terminal width detection used STDOUT – but progress bars render to STDERR.
      Fix this.
- [ ] `gorm.io/driver/sqlite` wraps `github.com/mattn/go-sqlite3` which is a CGO
      package. This might cause issues?
    - Either use `https://github.com/glebarez/sqlite`, which is unmaintained though
    - Cross-compile will be a pain point: goreleaser + zig for CGO to cross-compile
      for all targets
- [ ] Add tests specifically for Windows / test with matrix strategy in CI for Windows
- [ ] Research whether Windows uses different line endings (`\r\n` vs`\n`).
      Should the CLI handle this – or is the user supposed to provide compatible
      input?
- [ ] Windows uses different path separators (`\` vs `/`). Is there any failure point
      in the application where this might cause issues?