import { fileURLToPath } from "node:url";

import { svelte } from "@sveltejs/vite-plugin-svelte";
import { defineConfig } from "vitest/config";

const isCi =
  Boolean(process.env.CI) ||
  Boolean(process.env.GITHUB_ACTIONS) ||
  Boolean(process.env.GITHUB_WORKFLOW);

export default defineConfig({
  plugins: [svelte()],
  resolve: {
    conditions: ["browser"],
    alias: {
      $lib: fileURLToPath(new URL("./src/lib", import.meta.url)),
    },
  },
  test: {
    include: ["tests/unit/**/*.test.js", "src/**/__tests__/**/*.test.js"],
    environment: "node",
    // Keep local jsdom/Go conformance workers within a shared machine's
    // capacity rather than timing out while every CPU starts a cold module.
    ...(!isCi ? { maxWorkers: 4, minWorkers: 1 } : {}),
    ...(isCi
      ? {
          pool: "forks",
          poolOptions: {
            forks: {
              singleFork: true,
            },
          },
          fileParallelism: false,
          sequence: {
            shuffle: false,
          },
        }
      : {}),
  },
});
