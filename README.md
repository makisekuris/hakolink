<div align="center">

![alt text](assets/Web/PNG/HakoLink-Lockup-Light-64px.png)

[HOMEPAGE](https://hakolink.misaguru.com)

HakoLink is a file-sharing tool for local networks, built with Go and MyGo. From a web browser, devices on the same network can download files you share or send files to you through a receive link.

</div>

## Terminal quickstart

Run `make cli` to build `hakolink` under `dist/<os>-<arch>/`. With the executable on your PATH, run one of these commands in an interactive terminal.

```sh
hakolink share report.pdf --qr --once
hakolink share slides.pdf ./photos --lifetime 2h --max-downloads 3
hakolink receive --dir ./inbox --qr
```

A single file gets a direct link. Multiple files or a folder get one group page. Limits apply to each file. Press `v` to toggle the QR code, `y` to copy the selected URL or `q` to quit. Quitting closes all links and interrupts active transfers.

For scripts and SSH sessions without a terminal, use `--headless`. It prints one URL per line to stdout and sends logs and optional QR codes to stderr. Use `--json` to get JSON Lines events on stdout. Both modes run in the foreground.

```sh
hakolink share report.pdf --headless --once --idle-timeout 10m
hakolink receive --dir ./inbox --json --once --progress
```

Run `hakolink --help` for all options.
