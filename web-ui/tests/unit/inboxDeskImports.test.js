import { existsSync, readFileSync } from "node:fs";
import { resolve, dirname, basename } from "node:path";
import { parseAst } from "vite";
import { parse } from "svelte/compiler";
import { expect, it } from "vitest";

it("keeps both desk roots free of workspace dependencies, including lazy imports and re-exports", () => {
  const lib = resolve("src/lib");
  const seen = new Set();
  function visit(file) {
    if (seen.has(file)) return;
    seen.add(file);
    expect(basename(file).split(".")[0], file).not.toMatch(
      /^(anxCoreClient.*|coreClient.*|agentRoster|AgentsNavCount|AppRail|actorSession|localWorkScope|readerScope|PromoteRulingModal|LoopFactsCard|AgentPicker|HandoffPicker|ContextDrawer|mutationOutbox)$/i,
    );
    if (file.endsWith(".css") || file.endsWith(".json")) return;
    const source = readFileSync(file, "utf8");
    const ast = file.endsWith(".svelte")
      ? parse(source, { modern: true })
      : parseAst(source);
    function walk(node) {
      if (!node || typeof node !== "object") return;
      if (node.type === "Literal" || node.type === "TemplateElement")
        expect(String(node.value?.raw ?? node.value), file).not.toContain(
          "/rulings",
        );
      if (
        node.source &&
        /^(ImportExpression|ImportDeclaration|ExportNamedDeclaration|ExportAllDeclaration)$/.test(
          node.type,
        )
      ) {
        const spec = node.source.value;
        expect(typeof spec, file).toBe("string");
        if (spec.startsWith(".") || spec.startsWith("$lib/")) {
          const path = resolve(
            dirname(file),
            spec.replace(/^\$lib\//, lib + "/"),
          );
          visit(existsSync(path) ? path : path + ".js");
        }
      }
      Object.values(node).forEach(walk);
    }
    walk(ast);
  }
  visit(resolve(lib, "attentionHost.js"));
  visit(resolve(lib, "components/inbox/DeskInboxShell.svelte"));
  expect([...seen].map((p) => basename(p))).toContain("ThreadComposer.svelte");
});
