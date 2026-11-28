#!/usr/bin/env node
/**
 * Release workflow shape gate. Exits 0 when no release workflow exists
 * yet, or when every release workflow under the workflows directory
 * has the shape the release rules require. Exits 1 with one line per
 * problem otherwise.
 *
 * Usage: node scripts/check-release-workflow.mjs [workflows-dir]
 *
 * A release workflow is a file named release*.yml or release*.yaml.
 * It must define a job named `verify` that runs every required check,
 * and a job named `publish` whose `needs` lists `verify`. The check is
 * textual, so comment lines are ignored and a command only counts when
 * it appears in the verify job itself.
 *
 * It also requires a `main-guard` job that runs `git merge-base
 * --is-ancestor` against `origin/main`, and every other job must reach
 * it through `needs`, so a tag outside main runs nothing else.
 *
 * Archives carry the Android agent APK and the prebuilt iOS Simulator
 * runner, so the `build` job must need the jobs that make them, fetch
 * their artifacts and stage the share tree before goreleaser runs, and
 * the `verify` job must check the bundled files.
 */

import { existsSync, readdirSync, readFileSync } from "node:fs";
import { join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const ROOT = fileURLToPath(new URL("..", import.meta.url));
const DEFAULT_DIR = join(ROOT, ".github", "workflows");

const VERIFY_JOB = "verify";
const PUBLISH_JOB = "publish";
const GUARD_JOB = "main-guard";
const BUILD_JOB = "build";
const BUNDLED_PRODUCER_JOBS = ["android-apk", "ios-runner"];

const REQUIRED_CHECKS = [
  { label: "macOS code signature check", pattern: /codesign\s+--verify\s+--strict/ },
  { label: "Developer ID authority check", pattern: /Authority=Developer ID Application/ },
  { label: "notarization status check", pattern: /notarytool[\s\S]*Accepted|Accepted[\s\S]*notarytool/ },
  { label: "Android APK signature check", pattern: /apksigner\s+verify/ },
  { label: "checksum verification", pattern: /shasum\s+-a\s+256\s+-c/ },
  { label: "bundled files check", pattern: /share\/atomyx\/android\/atomyx-agent\.apk[\s\S]*cmp\s|cmp\s[\s\S]*share\/atomyx\/android\/atomyx-agent\.apk/ },
];

const BUILD_ORDER = {
  label: "artifact download and share staging before goreleaser",
  pattern: /download-artifact[\s\S]*release-extra[\s\S]*release-stage-share\.sh[\s\S]*goreleaser/,
};

function stripComments(text) {
  return text
    .split("\n")
    .filter((line) => !/^\s*#/.test(line))
    .join("\n");
}

/** Splits the text under the top-level `jobs:` key into one block per job. */
function splitJobs(text) {
  const lines = text.split("\n");
  const start = lines.findIndex((line) => /^jobs:\s*$/.test(line));
  if (start === -1) return new Map();
  const jobs = new Map();
  let current = null;
  for (let i = start + 1; i < lines.length; i++) {
    const line = lines[i];
    if (/^\S/.test(line)) break;
    const header = /^ {2}([A-Za-z0-9_-]+):\s*$/.exec(line);
    if (header) {
      current = header[1];
      jobs.set(current, []);
      continue;
    }
    if (current) jobs.get(current).push(line);
  }
  return new Map([...jobs].map(([name, body]) => [name, body.join("\n")]));
}

/** Returns the job names listed in the job block's `needs` key. */
function needsOf(body) {
  const inline = /^ {4}needs:\s*\[([^\]]*)\]/m.exec(body);
  if (inline) return inline[1].split(",").map((s) => s.trim().replace(/^["']|["']$/g, ""));
  const scalar = /^ {4}needs:\s*([A-Za-z0-9_-]+)\s*$/m.exec(body);
  if (scalar) return [scalar[1]];
  const block = /^ {4}needs:\s*\n((?: {6}- .*\n?)+)/m.exec(body);
  if (block) {
    return block[1]
      .split("\n")
      .map((l) => l.replace(/^\s*-\s*/, "").trim())
      .filter(Boolean);
  }
  return [];
}

/** True when the job reaches `target` through its needs chain. */
function reaches(jobs, job, target, seen = new Set()) {
  if (seen.has(job)) return false;
  seen.add(job);
  const body = jobs.get(job);
  if (body === undefined) return false;
  return needsOf(body).some((n) => n === target || reaches(jobs, n, target, seen));
}

function checkWorkflow(name, raw) {
  const problems = [];
  const jobs = splitJobs(stripComments(raw));
  const verify = jobs.get(VERIFY_JOB);
  const publish = jobs.get(PUBLISH_JOB);

  if (verify === undefined) {
    problems.push(`${name}: missing the \`${VERIFY_JOB}\` job`);
  } else {
    for (const check of REQUIRED_CHECKS) {
      if (!check.pattern.test(verify)) {
        problems.push(`${name}: the \`${VERIFY_JOB}\` job lacks the ${check.label}`);
      }
    }
  }

  const guard = jobs.get(GUARD_JOB);
  if (guard === undefined) {
    problems.push(`${name}: missing the \`${GUARD_JOB}\` job`);
  } else {
    if (!/merge-base\s+--is-ancestor/.test(guard) || !/origin\/main/.test(guard)) {
      problems.push(
        `${name}: the \`${GUARD_JOB}\` job does not run merge-base --is-ancestor against origin/main`,
      );
    }
    for (const job of jobs.keys()) {
      if (job !== GUARD_JOB && !reaches(jobs, job, GUARD_JOB)) {
        problems.push(`${name}: the \`${job}\` job does not depend on \`${GUARD_JOB}\``);
      }
    }
  }

  const build = jobs.get(BUILD_JOB);
  if (build === undefined) {
    problems.push(`${name}: missing the \`${BUILD_JOB}\` job`);
  } else {
    const needs = needsOf(build);
    for (const producer of BUNDLED_PRODUCER_JOBS) {
      if (!needs.includes(producer)) {
        problems.push(`${name}: the \`${BUILD_JOB}\` job does not list \`${producer}\` in needs`);
      }
    }
    if (!BUILD_ORDER.pattern.test(build)) {
      problems.push(`${name}: the \`${BUILD_JOB}\` job lacks the ${BUILD_ORDER.label}`);
    }
  }

  if (publish === undefined) {
    problems.push(`${name}: missing the \`${PUBLISH_JOB}\` job`);
  } else if (!needsOf(publish).includes(VERIFY_JOB)) {
    problems.push(`${name}: the \`${PUBLISH_JOB}\` job does not list \`${VERIFY_JOB}\` in needs`);
  }
  return problems;
}

function main() {
  const dir = resolve(process.argv[2] ?? DEFAULT_DIR);
  const files = existsSync(dir)
    ? readdirSync(dir).filter((f) => /^release.*\.ya?ml$/.test(f))
    : [];
  if (files.length === 0) {
    console.log("PASS: no release workflow to check");
    return 0;
  }
  const problems = files.flatMap((f) => checkWorkflow(f, readFileSync(join(dir, f), "utf8")));
  if (problems.length > 0) {
    for (const p of problems) console.error(`FAIL: ${p}`);
    return 1;
  }
  console.log(`PASS: ${files.length} release workflow(s) have the required shape`);
  return 0;
}

process.exit(main());
