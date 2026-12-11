# rocketreach

`rocketreach` searches, looks up and enriches contacts with the [RocketReach API](https://rocketreach.co/api) from your terminal. It's built for scripts and AI coding agents as much as for people: output is JSON when piped, and exit codes tell you what went wrong.

## Install

On macOS or Linux with [Homebrew](https://brew.sh):

```sh
brew install rocketreach/cli/rocketreach
```

This also installs shell completions for bash, zsh and fish. `brew upgrade rocketreach` updates it.

On macOS or Linux without Homebrew, the install script downloads the latest release for your machine, checks it against the release's `checksums.txt`, and puts `rocketreach` in `~/.local/bin`. It needs `curl` and `tar`, and no sudo:

```sh
curl -fsSL https://raw.githubusercontent.com/rocketreach/rocketreach-cli/main/install.sh | sh
```

To read the script before running it, download it first:

```sh
curl -fsSLO https://raw.githubusercontent.com/rocketreach/rocketreach-cli/main/install.sh
less install.sh
sh install.sh
```

Run it again to upgrade. To install a specific version, set `ROCKETREACH_VERSION`, as in `ROCKETREACH_VERSION=1.2.3 sh install.sh`. If `~/.local/bin` isn't on your `PATH`, the script prints the line to add to your shell's startup file.

On macOS, Linux or Windows with Node.js 18 or newer, install it from npm:

```sh
npm install -g @rocketreach/cli
```

`npm update -g @rocketreach/cli` upgrades it. To run it without installing, use `npx @rocketreach/cli` in place of `rocketreach`:

```sh
npx @rocketreach/cli --version
```

Or download the archive for your platform from [Releases](https://github.com/rocketreach/rocketreach-cli/releases), check it against `checksums.txt`, and put the `rocketreach` binary on your `PATH`. Archives are named `rocketreach_<version>_<os>_<arch>`, with a `tar.gz` for macOS and Linux and a `zip` for Windows, on amd64 and arm64.

With Go 1.27 or newer you can build it yourself instead:

```sh
go install github.com/rocketreach/rocketreach-cli/cmd/rocketreach@latest
```

## Authenticate

You need a RocketReach API key; see the [API docs](https://rocketreach.co/api) for how to get one.

```sh
rocketreach auth login                    # prompts for the key, stores it in the OS keychain
rocketreach auth login --insecure-storage # stores it in plain text in the config file instead
rocketreach auth status                   # shows which key is in use and checks it
rocketreach auth logout                   # removes the stored key
```

The CLI looks for the API key in this order:

1. The `ROCKETREACH_API_KEY` environment variable. Use this in CI and scripts.
2. The OS keychain, set by `rocketreach auth login`.
3. `api_key` in `~/.config/rocketreach/config.yaml`. `auth login` writes the key there with `--insecure-storage`, or with a warning when no keychain is available. The directory is `$XDG_CONFIG_HOME/rocketreach` when that's set; override it with `ROCKETREACH_CONFIG_DIR`.

## Usage

```sh
# Account
rocketreach account                      # details and credit usage
rocketreach account new-key              # rotate the API key (asks first; --yes in scripts)

# People
rocketreach person lookup --email jane@example.com --wait
rocketreach person lookup --name "Jane Doe" --employer Acme --with-company
rocketreach person status --id 123456
rocketreach person search --title CTO --location "United States" --filter company_size=51-200
rocketreach person bulk-lookup --file people.csv --wait

# Companies
rocketreach company lookup --domain rocketreach.co
rocketreach company search --industry "Computer Software" --employees 201-500

# Email
rocketreach email verify a@x.com b@y.com

# Universal-credit API
rocketreach universal account
rocketreach universal person lookup --email jane@example.com --reveal professional-email,phone --wait
rocketreach universal person search --title CTO
rocketreach universal person bulk-lookup --file people.csv
rocketreach universal person status --request-id <id>
rocketreach universal person signals --id 123456 --category job_change_signal
rocketreach universal company lookup --domain rocketreach.co
rocketreach universal company search --name Acme
rocketreach universal company signals --domain acme.com --category news_signal --since 2026-10-01
```

Lookups run asynchronously. `--wait` polls until they finish; without it you may get partial results, which `person status` can check later. `--help` on any command lists its flags.

Search commands have flags for common fields, and `--filter field=value` sets any other query field. Bulk lookups read either a CSV with a header row, its columns named after the API's query fields (`email`, `linkedin_url`, `name`, `current_employer`), or a JSON array of query objects.

You get a table on a terminal and JSON when you pipe the output; force one with `-o json` or `-o table`. JSON output is the API's raw response.

### Exit codes

| Code | Meaning |
|---|---|
| 0 | success |
| 1 | other error |
| 2 | invalid usage |
| 3 | missing or rejected API key (401/403) |
| 4 | not found (404) |
| 5 | rate limited (429, after retries) |
| 6 | out of credits (402) |

## Versions

Releases follow [semantic versioning](https://semver.org). Before v1.0.0, a minor version can include breaking changes. `rocketreach --version` prints the version you're running.

## Support

This repository only receives releases. It doesn't take issues or pull requests. For help with the CLI or the API, contact us through the [RocketReach help center](https://knowledgebase.rocketreach.co).

## License

[MIT](LICENSE)
