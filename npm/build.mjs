#!/usr/bin/env node
// Builds the CLI's npm packages: a package per release target holding that
// target's binary, plus @rocketreach/cli, the launcher that depends on all of
// them optionally. npm installs only the platform package whose os and cpu
// match the machine.
//
//   node npm/build.mjs [--dist dist] [--out dist/npm] [--pack]
//   node npm/build.mjs --binaries DIR --version vX.Y.Z --out DIR [--pack]
//
// The first form takes the binaries and the version from GoReleaser's dist/.
// Run it from the repo root after `goreleaser release` (a snapshot is fine).
// The second takes them from DIR/rocketreach_<goos>_<goarch>/, where the public
// repo's npm workflow unpacks a GitHub Release's archives.
//
// The packages are written to --out, one directory each; --pack also runs
// `npm pack` on each, leaving the tarballs in --out. Either way it prints one
// path per package, the launcher last. Nothing is published.

import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import { createRequire } from 'node:module';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { parseArgs } from 'node:util';

const require = createRequire(import.meta.url);
const { PLATFORMS, binaryName, platformPackage } = require('./cli/lib/launcher.js');

const here = path.dirname(fileURLToPath(import.meta.url));
const repoRoot = path.join(here, '..');

const LAUNCHER = '@rocketreach/cli';
const OS_NAMES = { darwin: 'macOS', linux: 'Linux', win32: 'Windows' };

function fail(message) {
  console.error(`npm/build.mjs: ${message}`);
  process.exit(1);
}

function readJSON(file) {
  try {
    return JSON.parse(fs.readFileSync(file, 'utf8'));
  } catch (err) {
    fail(`couldn't read ${file} (${err.code || err.message}). Run goreleaser first, e.g. make snapshot.`);
  }
}

function writeJSON(file, value) {
  fs.writeFileSync(file, `${JSON.stringify(value, null, 2)}\n`);
}

// npm drops semver build metadata, so a snapshot's 0.1.0-snapshot+0b969e8
// becomes 0.1.0-snapshot. Strip it here so every package agrees.
function npmVersion(version) {
  const stripped = version.replace(/\+.*$/, '');
  if (!/^\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?$/.test(stripped)) {
    fail(`GoReleaser's version ${version} isn't a semver npm accepts.`);
  }
  return stripped;
}

// Finds each target's binary in GoReleaser's artifact list. Fails if the list
// and PLATFORMS disagree, so a target added to .goreleaser.yaml can't silently
// miss its npm package.
function findBinaries(distDir) {
  const artifacts = readJSON(path.join(distDir, 'artifacts.json'));
  const binaries = artifacts.filter((a) => a.type === 'Binary' && a.extra && a.extra.ID === 'rocketreach');
  for (const b of binaries) {
    if (!PLATFORMS.some((p) => p.goos === b.goos && p.goarch === b.goarch)) {
      fail(`GoReleaser built ${b.goos}/${b.goarch}, which has no npm package. Add it to PLATFORMS in npm/cli/lib/launcher.js.`);
    }
  }
  return PLATFORMS.map((platform) => {
    const matches = binaries.filter((b) => b.goos === platform.goos && b.goarch === platform.goarch);
    if (matches.length !== 1) {
      fail(`expected one ${platform.goos}/${platform.goarch} binary in ${distDir}/artifacts.json, found ${matches.length}.`);
    }
    // GoReleaser records paths relative to the directory it ran in, which this
    // script has to run in too.
    const binary = path.resolve(matches[0].path);
    if (!fs.existsSync(binary)) {
      fail(`${binary} doesn't exist. Run this from the directory GoReleaser ran in (the repo root).`);
    }
    return { platform, binary };
  });
}

// Finds each target's binary in a directory of unpacked release archives:
// DIR/rocketreach_<goos>_<goarch>/rocketreach[.exe]. Like findBinaries, fails
// if the directory and PLATFORMS disagree.
function binariesFromDir(dir) {
  let entries;
  try {
    entries = fs.readdirSync(dir);
  } catch (err) {
    fail(`couldn't read ${dir} (${err.code || err.message}).`);
  }
  const expected = new Map(PLATFORMS.map((p) => [`rocketreach_${p.goos}_${p.goarch}`, p]));
  for (const entry of entries) {
    if (!expected.has(entry)) {
      fail(`${path.join(dir, entry)} isn't a target with an npm package. Add it to PLATFORMS in npm/cli/lib/launcher.js.`);
    }
  }
  return [...expected].map(([name, platform]) => {
    const binary = path.join(dir, name, binaryName(platform.os));
    if (!fs.existsSync(binary)) {
      fail(`${binary} is missing.`);
    }
    return { platform, binary };
  });
}

function common() {
  return {
    license: 'MIT',
    homepage: 'https://rocketreach.co/api',
    repository: { type: 'git', url: 'git+https://github.com/rocketreach/rocketreach-cli.git' },
    // Scoped packages publish as private unless told otherwise.
    publishConfig: { access: 'public' },
  };
}

function buildPlatformPackage(outDir, { platform, binary }, version) {
  const name = platformPackage(platform.os, platform.cpu);
  const dir = path.join(outDir, path.basename(name));
  const label = `${OS_NAMES[platform.os]} on ${platform.cpu}`;
  fs.mkdirSync(path.join(dir, 'bin'), { recursive: true });

  const target = path.join(dir, 'bin', binaryName(platform.os));
  fs.copyFileSync(binary, target);
  fs.chmodSync(target, 0o755);
  fs.copyFileSync(path.join(repoRoot, 'LICENSE'), path.join(dir, 'LICENSE'));
  fs.writeFileSync(
    path.join(dir, 'README.md'),
    `# ${name}\n\nThe \`rocketreach\` binary for ${label}. Install [\`${LAUNCHER}\`](https://www.npmjs.com/package/${LAUNCHER}) instead, which picks the right package for your platform.\n`,
  );
  writeJSON(path.join(dir, 'package.json'), {
    name,
    version,
    description: `The rocketreach binary for ${label}. Install ${LAUNCHER} instead.`,
    ...common(),
    os: [platform.os],
    cpu: [platform.cpu],
    files: ['bin'],
    // Yarn PnP leaves packages zipped unless told otherwise, and a binary has
    // to be on disk to run.
    preferUnplugged: true,
  });
  return dir;
}

function buildLauncher(outDir, version) {
  const dir = path.join(outDir, 'cli');
  for (const entry of ['bin', 'lib', 'README.md']) {
    fs.cpSync(path.join(here, 'cli', entry), path.join(dir, entry), { recursive: true });
  }
  fs.copyFileSync(path.join(repoRoot, 'LICENSE'), path.join(dir, 'LICENSE'));
  writeJSON(path.join(dir, 'package.json'), {
    name: LAUNCHER,
    version,
    description: 'Search, look up and enrich contacts with RocketReach from the terminal',
    keywords: ['rocketreach', 'cli'],
    ...common(),
    bin: { rocketreach: 'bin/rocketreach.js' },
    files: ['bin', 'lib'],
    engines: { node: '>=18' },
    optionalDependencies: Object.fromEntries(PLATFORMS.map((p) => [platformPackage(p.os, p.cpu), version])),
  });
  return dir;
}

function pack(dir) {
  const output = execFileSync('npm', ['pack', '--json', '--pack-destination', '..'], {
    cwd: dir,
    encoding: 'utf8',
    shell: process.platform === 'win32',
  });
  return JSON.parse(output)[0].filename;
}

const { values } = parseArgs({
  options: {
    dist: { type: 'string' },
    binaries: { type: 'string' },
    version: { type: 'string' },
    out: { type: 'string' },
    pack: { type: 'boolean', default: false },
  },
});

let version;
let binaries;
let outDir;
if (values.binaries !== undefined) {
  if (values.dist !== undefined) {
    fail('use --dist or --binaries, not both.');
  }
  if (values.version === undefined || values.out === undefined) {
    fail('--binaries needs --version and --out.');
  }
  version = npmVersion(values.version.replace(/^v/, ''));
  binaries = binariesFromDir(path.resolve(values.binaries));
  outDir = path.resolve(values.out);
} else {
  if (values.version !== undefined) {
    fail('--version goes with --binaries. With --dist, the version comes from metadata.json.');
  }
  const distDir = path.resolve(values.dist ?? 'dist');
  version = npmVersion(readJSON(path.join(distDir, 'metadata.json')).version);
  binaries = findBinaries(distDir);
  outDir = path.resolve(values.out ?? path.join(distDir, 'npm'));
}

fs.rmSync(outDir, { recursive: true, force: true });
fs.mkdirSync(outDir, { recursive: true });
const dirs = [...binaries.map((b) => buildPlatformPackage(outDir, b, version)), buildLauncher(outDir, version)];

for (const dir of dirs) {
  console.log(values.pack ? path.join(outDir, pack(dir)) : dir);
}
