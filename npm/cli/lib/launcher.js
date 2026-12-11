// Finds the rocketreach binary in this platform's package and runs it in place
// of this process: same arguments, stdio, exit code and signals.
//
// Kept to plain CommonJS with no dependencies so it runs on every Node version
// in package.json's engines field.
'use strict';

const { spawn } = require('node:child_process');
const os = require('node:os');
const path = require('node:path');

const SCOPE = '@rocketreach';
const LAUNCHER = `${SCOPE}/cli`;
const RELEASES = 'https://github.com/rocketreach/rocketreach-cli/releases';

// One npm package per release target. goos and goarch are GoReleaser's names
// (see .goreleaser.yaml); os and cpu are Node's process.platform and
// process.arch, which npm matches against the package's os and cpu fields.
const PLATFORMS = [
  { goos: 'darwin', goarch: 'amd64', os: 'darwin', cpu: 'x64' },
  { goos: 'darwin', goarch: 'arm64', os: 'darwin', cpu: 'arm64' },
  { goos: 'linux', goarch: 'amd64', os: 'linux', cpu: 'x64' },
  { goos: 'linux', goarch: 'arm64', os: 'linux', cpu: 'arm64' },
  { goos: 'windows', goarch: 'amd64', os: 'win32', cpu: 'x64' },
  { goos: 'windows', goarch: 'arm64', os: 'win32', cpu: 'arm64' },
];

class LauncherError extends Error {}

function platformPackage(platform, arch) {
  return `${SCOPE}/cli-${platform}-${arch}`;
}

function binaryName(platform) {
  return platform === 'win32' ? 'rocketreach.exe' : 'rocketreach';
}

function supported() {
  return PLATFORMS.map((p) => `${p.os}-${p.cpu}`).sort();
}

function findBinary({ platform = process.platform, arch = process.arch, resolve = require.resolve } = {}) {
  if (!PLATFORMS.some((p) => p.os === platform && p.cpu === arch)) {
    throw new LauncherError(
      [
        `rocketreach: there's no npm package for ${platform}-${arch}.`,
        `Supported platforms: ${supported().join(', ')}.`,
        `Download a binary for your platform from ${RELEASES} instead.`,
      ].join('\n'),
    );
  }

  const pkg = platformPackage(platform, arch);
  let manifest;
  try {
    manifest = resolve(`${pkg}/package.json`);
  } catch (err) {
    if (err.code !== 'MODULE_NOT_FOUND') {
      throw err;
    }
    throw new LauncherError(
      [
        `rocketreach: the package with the binary for this platform, ${pkg}, isn't installed.`,
        `npm installs it as an optional dependency of ${LAUNCHER}, so it gets skipped when:`,
        '  - optional dependencies are turned off (--omit=optional, --no-optional, or omit=optional in .npmrc)',
        "  - your registry or mirror doesn't have the package",
        '  - a package-lock.json made on another platform left it out',
        '',
        'Reinstall with optional dependencies turned on:',
        `  npm install -g ${LAUNCHER} --include=optional`,
        'In a project, delete node_modules and package-lock.json, then run npm install again.',
      ].join('\n'),
    );
  }
  return path.join(path.dirname(manifest), 'bin', binaryName(platform));
}

function explainSpawnError(err, binary, platform = process.platform) {
  const reinstall = `Reinstall it with: npm install -g ${LAUNCHER}`;
  if (err.code === 'ENOENT') {
    const lines = [`rocketreach: ${binary} is missing.`];
    if (platform === 'win32') {
      lines.push('If it was there after installing, antivirus software may have quarantined it.');
    }
    lines.push(reinstall);
    return lines.join('\n');
  }
  if (platform === 'win32') {
    // Windows refuses to start a program its application control blocks.
    // Depending on the policy, Node reports that as EPERM, EACCES or UNKNOWN.
    return [
      `rocketreach: Windows couldn't start ${binary} (${err.code}).`,
      'The likely cause is Smart App Control or a security policy (WDAC, AppLocker or antivirus)',
      "blocking it, because rocketreach.exe isn't code-signed yet. Ask your IT team to allow it,",
      'or run rocketreach in WSL.',
    ].join('\n');
  }
  if (err.code === 'EACCES') {
    return [`rocketreach: ${binary} isn't executable.`, reinstall].join('\n');
  }
  return `rocketreach: couldn't start ${binary}: ${err.message}`;
}

// Signals to pass on to the binary. A terminal's Ctrl-C reaches the binary on
// its own, since it's in the same process group, but a signal sent only to this
// process (an agent or CI runner stopping it by PID) has to be forwarded.
//
// Windows has no signals to forward: child.kill() there kills the binary
// outright. Ctrl-C reaches the binary from the console, so this process only
// waits for it to exit.
const FORWARDED = process.platform === 'win32' ? [] : ['SIGINT', 'SIGTERM', 'SIGHUP', 'SIGQUIT'];
const IGNORED = process.platform === 'win32' ? ['SIGINT', 'SIGBREAK'] : [];

function run(binary, args) {
  return new Promise((resolve) => {
    const child = spawn(binary, args, { stdio: 'inherit' });
    const handlers = new Map();
    for (const signal of FORWARDED) {
      handlers.set(signal, () => {
        try {
          child.kill(signal);
        } catch {
          // The binary already exited.
        }
      });
    }
    for (const signal of IGNORED) {
      handlers.set(signal, () => {});
    }
    for (const [signal, handler] of handlers) {
      process.on(signal, handler);
    }
    const done = (result) => {
      for (const [signal, handler] of handlers) {
        process.removeListener(signal, handler);
      }
      resolve(result);
    };
    child.on('error', (error) => done({ error }));
    child.on('exit', (code, signal) => done({ code, signal }));
  });
}

async function main(args = process.argv.slice(2)) {
  let binary;
  try {
    binary = findBinary();
  } catch (err) {
    if (!(err instanceof LauncherError)) {
      throw err;
    }
    // Set the exit code and return rather than calling process.exit(), which
    // can drop this message while it's still being written to a pipe.
    process.stderr.write(`${err.message}\n`);
    process.exitCode = 1;
    return;
  }

  const result = await run(binary, args);
  if (result.error) {
    process.stderr.write(`${explainSpawnError(result.error, binary)}\n`);
    process.exitCode = 1;
    return;
  }
  if (result.signal) {
    // Die from the same signal, so a shell or script sees what killed the
    // binary. Exit with 128 + the signal number if this process survives it.
    process.kill(process.pid, result.signal);
    process.exit(128 + (os.constants.signals[result.signal] || 0));
  }
  process.exit(result.code);
}

module.exports = {
  PLATFORMS,
  LauncherError,
  binaryName,
  explainSpawnError,
  findBinary,
  main,
  platformPackage,
};
