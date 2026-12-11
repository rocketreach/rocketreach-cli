# @rocketreach/cli

`rocketreach` searches, looks up and enriches contacts with the [RocketReach API](https://rocketreach.co/api) from the terminal.

## Install

```sh
npm install -g @rocketreach/cli
rocketreach --help
```

Or run it without installing:

```sh
npx @rocketreach/cli --help
```

You need Node.js 18 or later. The package runs a prebuilt binary for macOS, Linux or Windows on x64 or arm64, and npm downloads only the one for your platform.

## Troubleshooting

**"the package with the binary for this platform … isn't installed"**: npm skipped the optional dependency that holds the binary. Reinstall with `npm install -g @rocketreach/cli --include=optional`. If you install through a registry mirror, check that it has the `@rocketreach/cli-*` packages.

**Windows won't start `rocketreach.exe`**: Smart App Control or a security policy (WDAC, AppLocker or antivirus) may be blocking it, because the binary isn't code-signed yet. Ask your IT team to allow it, or run `rocketreach` in WSL.

## License

MIT
