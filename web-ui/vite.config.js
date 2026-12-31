import { svelte } from "@sveltejs/vite-plugin-svelte";
import { fileURLToPath } from "node:url";

export default {
  plugins: [svelte()],
  build: {
    rollupOptions: {
      output: {
        manualChunks: {
          // Both the engine and the chart types load on ReportChart mount.
          "report-chart-core": ["echarts/core"],
          // Drafts use this at startup and the send journal imports it on demand.
          "local-work": ["./src/lib/localWorkStore.js"],
        },
      },
    },
  },
  resolve: { alias: { $lib: fileURLToPath(new URL("./src/lib", import.meta.url)) } },
};
