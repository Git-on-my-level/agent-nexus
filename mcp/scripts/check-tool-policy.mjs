#!/usr/bin/env node

import fs from "node:fs";
import path from "node:path";
import process from "node:process";

const repoRoot = path.resolve(import.meta.dirname, "../..");
const commandsPath = path.join(repoRoot, "contracts/gen/meta/commands.json");
const policyPath = path.join(repoRoot, "mcp/policy/default_tool_policy.yaml");
const reportPath = path.join(repoRoot, "mcp/docs/tool-coverage.md");

const validClassifications = new Set([
  "exposed_read",
  "exposed_write",
  "gated_admin",
  "gated_sensitive",
  "adapted",
  "unsupported_interactive",
  "unsupported_streaming",
  "unsupported_bootstrap_auth",
  "unsupported_shell_shaped",
  "unsupported_other",
]);

function unquote(value) {
  const trimmed = value.trim();
  if (
    (trimmed.startsWith('"') && trimmed.endsWith('"')) ||
    (trimmed.startsWith("'") && trimmed.endsWith("'"))
  ) {
    return trimmed.slice(1, -1);
  }
  return trimmed;
}

function parsePolicy(text) {
  const commands = new Map();
  const hostedDefaultCommands = [];
  const localCoreCommands = new Map();
  let commandSection = null;
  let inHostedDefaultCommands = false;
  let currentID = "";

  for (const rawLine of text.split(/\r?\n/)) {
    const line = rawLine.replace(/\s+$/, "");
    if (!line || line.trimStart().startsWith("#")) {
      continue;
    }
    if (line === "commands:" || line === "local_core_commands:") {
      commandSection = line === "commands:" ? commands : localCoreCommands;
      inHostedDefaultCommands = false;
      continue;
    }
    if (line === "hosted_default_commands:") {
      inHostedDefaultCommands = true;
      commandSection = null;
      currentID = "";
      continue;
    }
    if (inHostedDefaultCommands) {
      const itemMatch = line.match(/^  -\s+(.+)$/);
      if (itemMatch) {
        hostedDefaultCommands.push(unquote(itemMatch[1]));
        continue;
      }
      inHostedDefaultCommands = false;
    }
    if (!commandSection) {
      continue;
    }

    const commandMatch = line.match(/^  "([^"]+)":\s*$/);
    if (commandMatch) {
      currentID = commandMatch[1];
      if (commandSection.has(currentID)) {
        throw new Error(`duplicate policy command ${currentID}`);
      }
      commandSection.set(currentID, {});
      continue;
    }

    const fieldMatch = line.match(/^    ([a-z_]+):\s*(.+)$/);
    if (fieldMatch && currentID) {
      commandSection.get(currentID)[fieldMatch[1]] = unquote(fieldMatch[2]);
      continue;
    }

    throw new Error(`unsupported policy YAML line: ${rawLine}`);
  }

  return { commands, hostedDefaultCommands, localCoreCommands };
}

function commandGroup(command) {
  return command.group || command.command_id.split(".")[0];
}

function countBy(items, keyFn) {
  const counts = new Map();
  for (const item of items) {
    const key = keyFn(item);
    counts.set(key, (counts.get(key) || 0) + 1);
  }
  return [...counts.entries()].sort(([a], [b]) => a.localeCompare(b));
}

function markdownTable(headers, rows) {
  return [
    `| ${headers.join(" | ")} |`,
    `| ${headers.map(() => "---").join(" | ")} |`,
    ...rows.map((row) => `| ${row.join(" | ")} |`),
  ].join("\n");
}

function isStandaloneExposed(classification) {
  return (
    classification === "exposed_read" ||
    classification === "exposed_write" ||
    classification === "adapted"
  );
}

function buildReport(metadata, policy, hostedDefaultSet, localCoreCommands) {
  const commands = metadata.commands.map((command) => ({
    ...command,
    group: commandGroup(command),
    policy: policy.get(command.command_id),
  }));

  const groupRows = countBy(commands, (command) => command.group).map(
    ([group, count]) => [group, String(count)],
  );
  const classificationRows = countBy(
    commands,
    (command) => command.policy.classification,
  ).map(([classification, count]) => [classification, String(count)]);
  const surfaceRows = [
    [
      "standalone default",
      String(
        commands.filter((command) =>
          isStandaloneExposed(command.policy.classification),
        ).length,
      ),
      "exposed_read + exposed_write + adapted",
    ],
    [
      "hosted default",
      String(
        commands.filter((command) => hostedDefaultSet.has(command.command_id))
          .length,
      ),
      "explicit read-only private-app allowlist",
    ],
    [
      "gated",
      String(
        commands.filter((command) =>
          command.policy.classification.startsWith("gated_"),
        ).length,
      ),
      "requires explicit admin/sensitive policy scope",
    ],
    [
      "adapted",
      String(
        commands.filter(
          (command) => command.policy.classification === "adapted",
        ).length,
      ),
      "provider compatibility adapters",
    ],
    [
      "unsupported",
      String(
        commands.filter((command) =>
          command.policy.classification.startsWith("unsupported_"),
        ).length,
      ),
      "not represented as direct MCP tools in v1",
    ],
  ];
  const commandRows = commands
    .slice()
    .sort((a, b) => a.command_id.localeCompare(b.command_id))
    .map((command) => [
      command.command_id,
      command.group,
      command.method || "",
      command.path || "",
      command.policy.classification,
      command.policy.reason,
    ]);

  const localCoreRows = [...localCoreCommands].map(([command, entry]) => [
    command,
    entry.classification,
    entry.reason,
  ]);
  return `# MCP Tool Coverage

Generated from \`contracts/gen/meta/commands.json\` and \`mcp/policy/default_tool_policy.yaml\`.

- Command count: ${metadata.command_count}
- Contract version: ${metadata.contract_version}
- OpenAPI version: ${metadata.openapi_version}

## Counts by Group

${markdownTable(["Group", "Commands"], groupRows)}

## Counts by Classification

${markdownTable(["Classification", "Commands"], classificationRows)}

## Counts by Surface

${markdownTable(["Surface", "Commands", "Rule"], surfaceRows)}

## Command Inventory

${markdownTable(["Command", "Group", "Method", "Path", "Classification", "Reason"], commandRows)}

## Local core commands

${markdownTable(["Command", "Classification", "Reason"], localCoreRows)}
`;
}

function main() {
  const writeReport = process.argv.includes("--write-report");
  const metadata = JSON.parse(fs.readFileSync(commandsPath, "utf8"));
  const parsedPolicy = parsePolicy(fs.readFileSync(policyPath, "utf8"));
  const policy = parsedPolicy.commands;
  const hostedDefaultSet = new Set(parsedPolicy.hostedDefaultCommands);
  const errors = [];

  if (!Array.isArray(metadata.commands)) {
    errors.push("commands metadata does not contain a commands array");
  }
  if (metadata.command_count !== metadata.commands.length) {
    errors.push(
      `metadata command_count=${metadata.command_count} but commands length=${metadata.commands.length}`,
    );
  }

  const metadataIDs = new Set(
    metadata.commands.map((command) => command.command_id),
  );
  for (const command of metadata.commands) {
    const entry = policy.get(command.command_id);
    if (!entry) {
      errors.push(`missing policy entry for ${command.command_id}`);
      continue;
    }
    if (!validClassifications.has(entry.classification)) {
      errors.push(
        `${command.command_id} has invalid classification ${entry.classification || ""}`,
      );
    }
    if (!entry.reason || entry.reason.length < 8) {
      errors.push(`${command.command_id} needs a stable reason`);
    }
  }
  for (const policyID of policy.keys()) {
    if (!metadataIDs.has(policyID)) {
      errors.push(
        `policy entry ${policyID} is not in generated command metadata`,
      );
    }
  }
  for (const [command, entry] of parsedPolicy.localCoreCommands) {
    if (
      !command.startsWith("anx-core ") ||
      entry.classification !== "gated_admin" ||
      (entry.reason || "").length < 8
    ) {
      errors.push(
        `local core command ${command} requires gated_admin and a stable reason`,
      );
    }
  }
  for (const commandID of hostedDefaultSet) {
    if (!metadataIDs.has(commandID)) {
      errors.push(
        `hosted default command ${commandID} is not in generated command metadata`,
      );
      continue;
    }
    const entry = policy.get(commandID);
    if (!entry || entry.classification !== "exposed_read") {
      errors.push(
        `hosted default command ${commandID} must be classified exposed_read`,
      );
    }
  }

  if (errors.length > 0) {
    for (const error of errors) {
      console.error(`tool policy error: ${error}`);
    }
    process.exit(1);
  }

  const report = buildReport(
    metadata,
    policy,
    hostedDefaultSet,
    parsedPolicy.localCoreCommands,
  );
  if (writeReport) {
    fs.writeFileSync(reportPath, report);
  } else if (
    fs.existsSync(reportPath) &&
    fs.readFileSync(reportPath, "utf8") !== report
  ) {
    console.error(
      "tool policy error: mcp/docs/tool-coverage.md is stale; run with --write-report",
    );
    process.exit(1);
  }

  const classifications = countBy(
    metadata.commands,
    (command) => policy.get(command.command_id).classification,
  )
    .map(([classification, count]) => `${classification}=${count}`)
    .join(" ");
  console.log(
    `tool policy ok: ${metadata.commands.length} commands, ${policy.size} policy entries; ${classifications}`,
  );
}

main();
