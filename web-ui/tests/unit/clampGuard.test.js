import { readFileSync, readdirSync, statSync } from "node:fs";
import { dirname, join, relative, resolve } from "node:path";
import { fileURLToPath } from "node:url";

import { describe, expect, it } from "vitest";

/**
 * Every multi-line clamp goes through the shared `.clamp` in surfaces.css.
 * A hand-rolled one has shown a half-cut extra line wherever its box also
 * had vertical padding (a thread title, 2026-12-16); `.clamp` rules that out
 * and is the one place to pair a clamp with `headline()` and the clipped-only
 * tooltip.
 */
const src = resolve(dirname(fileURLToPath(import.meta.url)), "../../src");
const HOME = "lib/styles/surfaces.css";
const HAND_ROLLED =
  /-webkit-line-clamp\s*:|(?<![\w-])line-clamp-\d|-webkit-box-orient/;

function files(dir) {
  return readdirSync(dir).flatMap((name) => {
    const path = join(dir, name);
    if (statSync(path).isDirectory()) return files(path);
    return /\.(svelte|css|js)$/.test(name) ? [path] : [];
  });
}

describe("line clamps", () => {
  it("are all the shared .clamp", () => {
    const offenders = files(src)
      .filter((path) => relative(src, path) !== HOME)
      .flatMap((path) =>
        readFileSync(path, "utf8")
          .split("\n")
          .map((line, i) => ({ line, at: `${relative(src, path)}:${i + 1}` }))
          .filter(({ line }) => HAND_ROLLED.test(line))
          .map(({ at }) => at),
      );
    expect(offenders).toEqual([]);
  });

  it("keep vertical padding off the clamped box", () => {
    const css = readFileSync(join(src, HOME), "utf8");
    const rule = css.match(/\n\.clamp \{[^}]*\}/)?.[0] ?? "";
    expect(rule).toMatch(/padding-block:\s*0 !important/);
  });
});
