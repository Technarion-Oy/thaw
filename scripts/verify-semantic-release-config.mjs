#!/usr/bin/env node
// Verifies that semantic-release resolves ./release/release.config.js via
// --extends with the expected plugins and options — guarding against upstream
// regressions such as semantic-release#4351 where default plugins silently
// overrode shareable/extended configs and skipped @semantic-release/git,
// @semantic-release/changelog, and @semantic-release/exec.

import assert from "node:assert/strict";
import { resolveConfig, getLogger } from "@semantic-release/core";
import { SEMANTIC_RELEASE_DEFAULT_CONFIG } from "semantic-release/lib/definitions/constants.js";

const expectedPlugins = [
  "@semantic-release/commit-analyzer",
  "@semantic-release/release-notes-generator",
  "@semantic-release/changelog",
  "@semantic-release/exec",
  "@semantic-release/git",
  "@semantic-release/github",
];

const expectedGitAssets = [
  "build/config.yml",
  "build/darwin/Info.plist",
  "build/darwin/Info.dev.plist",
  "release/CHANGELOG.md",
];

const context = {
  cwd: process.cwd(),
  env: process.env,
  stdout: process.stdout,
  stderr: process.stderr,
};
context.logger = getLogger(context);

const { options } = await resolveConfig(
  context,
  { extends: "./release/release.config.js" },
  { baseConfig: SEMANTIC_RELEASE_DEFAULT_CONFIG, buildPlugins: true },
);

const pluginNames = options.plugins.map((entry) =>
  Array.isArray(entry) ? entry[0] : entry,
);

assert.deepEqual(
  pluginNames,
  expectedPlugins,
  `Resolved semantic-release plugins mismatch.\nExpected: ${JSON.stringify(expectedPlugins)}\nActual:   ${JSON.stringify(pluginNames)}`,
);
assert.ok(
  !pluginNames.includes("@semantic-release/npm"),
  "@semantic-release/npm must not be loaded",
);
assert.ok(
  options.branches.includes("main"),
  `Expected 'main' in branches, got ${JSON.stringify(options.branches)}`,
);

const pluginConfig = (name) => {
  const entry = options.plugins.find((p) => Array.isArray(p) && p[0] === name);
  return entry ? entry[1] : undefined;
};

const execCfg = pluginConfig("@semantic-release/exec");
assert.ok(
  execCfg?.prepareCmd?.includes("scripts/update-version.js"),
  `Expected @semantic-release/exec prepareCmd to invoke scripts/update-version.js, got ${JSON.stringify(execCfg)}`,
);

const gitCfg = pluginConfig("@semantic-release/git");
assert.deepEqual(
  gitCfg?.assets,
  expectedGitAssets,
  `Expected @semantic-release/git assets ${JSON.stringify(expectedGitAssets)}, got ${JSON.stringify(gitCfg?.assets)}`,
);

const githubCfg = pluginConfig("@semantic-release/github");
assert.deepEqual(githubCfg?.assets, [], "Expected @semantic-release/github assets to be []");
assert.equal(
  githubCfg?.successCommentCondition,
  false,
  "Expected @semantic-release/github successCommentCondition to be false",
);
assert.equal(
  githubCfg?.failCommentCondition,
  false,
  "Expected @semantic-release/github failCommentCondition to be false",
);
assert.equal(
  githubCfg?.successComment,
  undefined,
  "Deprecated successComment option must not be set",
);
assert.equal(
  githubCfg?.failComment,
  undefined,
  "Deprecated failComment option must not be set",
);
assert.equal(
  githubCfg?.failTitle,
  undefined,
  "Deprecated failTitle option must not be set",
);

console.log(
  `Verified semantic-release config: ${pluginNames.join(", ")}`,
);
