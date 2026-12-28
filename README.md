<div align="center">

![alt text](assets/Web/PNG/HakoLink-Lockup-Light-64px.png)

[HOMEPAGE](https://hakolink.misaguru.com)

HakoLink is a file-sharing tool for local networks, built with Go and MyGo. From a web browser, devices on the same network can download files you share or send files to you through a receive link.

</div>

[GitHub Releases](https://github.com/makisekuris/hakolink/releases) lists the available builds. Choose a `hakolink-` archive for the desktop app or a `hako-` archive for the CLI. Both use the same version. Check the archive against `SHA256SUMS` before extracting it.

## Desktop app

Run `make desktop` to build HakoLink under `dist/<os>-<arch>/`. Open `HakoLink.app` on macOS, `hakolink.exe` on Windows or `hakolink` on Linux. Run `make build` to build both the app and the CLI.

If you installed an older CLI as `hakolink`, move it off your PATH before installing the desktop app. On Linux, replace the old `hakolink-desktop.desktop` launcher with `share/applications/hakolink.desktop` and install the icons under `share/icons/`. On Windows, keep `hakolink_data` beside the renamed executable.

## Terminal quickstart

Run `make cli` to build `hako` under `dist/<os>-<arch>/`. With the executable on your PATH, run one of these commands in an interactive terminal.

```sh
hako share report.pdf --qr --once
hako share slides.pdf ./photos --lifetime 2h --max-downloads 3
hako receive --dir ./inbox --qr
```

A single file gets a direct link. Multiple files or a folder get one group page. Limits apply to each file. Press `v` to toggle the QR code, `y` to copy the selected URL or `q` to quit. Quitting closes all links and interrupts active transfers.

For scripts and SSH sessions without a terminal, use `--headless`. It prints one URL per line to stdout and sends logs and optional QR codes to stderr. Use `--json` to get JSON Lines events on stdout. Both modes run in the foreground.

```sh
hako share report.pdf --headless --once --idle-timeout 10m
hako receive --dir ./inbox --json --once --progress
```

Run `hako --help` for all options. The CLI previously used the command `hakolink`. Update scripts and aliases to use `hako`. From a source checkout, `go install ./cmd/hako` installs the new command.
