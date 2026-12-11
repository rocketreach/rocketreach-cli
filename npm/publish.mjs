#!/usr/bin/env node
// Publishes the CLI's npm packages for the public repo's npm workflow, from
// the package directories npm/build.mjs writes.
//
//   node npm/publish.mjs publish DIR...
//     publishes each package directory in the order given, with provenance.
//     A version already on npm is skipped, so a rerun finishes what a failed
//     run started. A version higher than every version of that package on npm
//     gets the latest tag, which `npm install` uses. Any other gets the
//     previous tag, so publishing an older release (a patch to an earlier
//     minor version, or a release the workflow missed) can't move users back
//     to it. Needs Node 22.14.0 or later, as npm trusted publishing does.
//
//   node npm/publish.mjs check-latest
//     fails unless @rocketreach/cli's latest tag is its highest version.
//
// Both run npm without a shell, so they don't run on Windows.

import { execFileSync, spawnSync } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const LAUNCHER = '@rocketreach/cli';
const MIN_NODE = '22.14.0';

// compareVersions(a, b) orders two MAJOR.MINOR.PATCH versions: negative when
// a is lower, positive when it's higher, 0 when they're equal.
export function compareVersions(a, b) {
  const pa = a.split('.').map((n) => Number.parseInt(n, 10) || 0);
  const pb = b.split('.').map((n) => Number.parseInt(n, 10) || 0);
  for (let i = 0; i < 3; i++) {
    if ((pa[i] || 0) !== (pb[i] || 0)) {
      return Math.sign((pa[i] || 0) - (pb[i] || 0));
    }
  }
  return 0;
}

function viewFailed(name, { stdout, stderr }) {
  return new Error(`npm view ${name} failed:\n${stderr || stdout}`);
}

// readVersions(name, result): the versions `npm view NAME versions --json`
// lists, or none when the package isn't on npm. Any other failure throws, so
// a registry error can't pass for an unpublished version.
export function readVersions(name, result) {
  if (result.status !== 0) {
    if (/E404/.test(`${result.stdout}\n${result.stderr}`)) {
      return [];
    }
    throw viewFailed(name, result);
  }
  return [].concat(JSON.parse(result.stdout));
}

// readLatest(name, result): the latest tag and the versions from `npm view
// NAME dist-tags versions --json`.
export function readLatest(name, result) {
  if (result.status !== 0) {
    throw viewFailed(name, result);
  }
  const info = JSON.parse(result.stdout);
  return { latest: info['dist-tags']?.latest, versions: [].concat(info.versions ?? []) };
}

export function publish({ dirs, npm, log, nodeVersion }) {
  if (compareVersions(nodeVersion, MIN_NODE) < 0) {
    throw new Error(`npm trusted publishing needs Node ${MIN_NODE} or later, and this is Node ${nodeVersion}.`);
  }
  for (const dir of dirs) {
    const { name, version } = JSON.parse(fs.readFileSync(path.join(dir, 'package.json'), 'utf8'));
    const published = npm.versions(name);
    if (published.includes(version)) {
      log(`${name}@${version} is already on npm`);
      continue;
    }
    const tag = published.every((v) => compareVersions(version, v) > 0) ? 'latest' : 'previous';
    log(`publishing ${name}@${version} as ${tag}`);
    npm.run(['publish', dir, '--provenance', '--access', 'public', '--tag', tag]);
  }
}

export function checkLatest({ npm, log }) {
  const { latest, versions } = npm.latest(LAUNCHER);
  const highest = versions.reduce((a, b) => (compareVersions(a, b) >= 0 ? a : b));
  if (latest !== highest) {
    throw new Error(`${LAUNCHER}'s latest tag is ${latest}, but its highest version is ${highest}`);
  }
  log(`${LAUNCHER}'s latest tag is its highest version, ${latest}`);
}

const realNpm = {
  versions: (name) => readVersions(name, spawnSync('npm', ['view', name, 'versions', '--json', '--prefer-online'], { encoding: 'utf8' })),
  latest: (name) => readLatest(name, spawnSync('npm', ['view', name, 'dist-tags', 'versions', '--json', '--prefer-online'], { encoding: 'utf8' })),
  run: (args) => execFileSync('npm', args, { stdio: 'inherit' }),
};

function main([command, ...args]) {
  const log = (line) => console.log(line);
  try {
    if (command === 'publish' && args.length > 0) {
      publish({ dirs: args, npm: realNpm, log, nodeVersion: process.versions.node });
    } else if (command === 'check-latest' && args.length === 0) {
      checkLatest({ npm: realNpm, log });
    } else {
      console.error('usage: node npm/publish.mjs publish DIR... | check-latest');
      process.exit(2);
    }
  } catch (err) {
    console.error(`publish: ${err.message}`);
    process.exit(1);
  }
}

// Node resolves symlinks in the module's own path, so compare real paths.
if (process.argv[1] && fs.realpathSync(process.argv[1]) === fileURLToPath(import.meta.url)) {
  main(process.argv.slice(2));
}
