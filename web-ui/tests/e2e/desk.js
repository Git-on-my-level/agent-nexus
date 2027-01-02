import { expect, test as base } from "@playwright/test";
import { execFile, spawn } from "node:child_process";
import { randomUUID } from "node:crypto";
import { once } from "node:events";
import { mkdtemp, rm } from "node:fs/promises";
import { createServer } from "node:net";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { promisify } from "node:util";
import { build } from "vite";

export { expect };

export const proposal = {
  title: "Which rollout should we use?",
  situation: "The release passed all checks.",
  options: [
    {
      id: "canary",
      label: "Start a canary",
      consequence: "Only staff see the change.",
    },
    {
      id: "all",
      label: "Deploy everywhere",
      consequence: "All users see the change.",
    },
    {
      id: "wait",
      label: "Wait until Monday",
      consequence: "Support can prepare.",
    },
  ],
  recommendation: "canary",
};

// anx-desk accepts a listen address but doesn't print the bound port for :0.
async function loopbackAddress() {
  const probe = createServer().listen(0, "127.0.0.1");
  await once(probe, "listening");
  const { address, port } = probe.address();
  probe.close();
  await once(probe, "close");
  return `${address}:${port}`;
}

export const test = base.extend({
  artifacts: [
    async ({}, use) => {
      const dir = await mkdtemp(join(tmpdir(), "desk-e2e-"));
      const binary = join(dir, "anx-desk");
      const ui = join(dir, "dist");
      try {
        await Promise.all([
          promisify(execFile)("go", ["build", "-o", binary, "./cmd/anx-desk"], {
            cwd: "../desk",
          }),
          build({ logLevel: "error", build: { outDir: ui } }),
        ]);
        await use({ binary, ui, dir });
      } finally {
        await rm(dir, { recursive: true, force: true });
      }
    },
    { scope: "worker", timeout: 120_000 },
  ],

  desk: async ({ artifacts, page, request }, use) => {
    const addr = await loopbackAddress();
    const origin = `http://${addr}`;
    const human = randomUUID();
    const agent = randomUUID();
    const db = join(artifacts.dir, randomUUID() + ".db");
    const server = spawn(
      artifacts.binary,
      ["-listen", addr, "-db", db, "-ui", artifacts.ui],
      {
        env: {
          ...process.env,
          ANX_BOOTSTRAP_TOKEN: agent,
          ANX_HUMAN_TOKEN: human,
        },
        stdio: "inherit",
      },
    );
    const exited = once(server, "close");
    const errors = [];
    const documents = [];
    page.on("request", (req) => {
      if (req.resourceType() === "document") documents.push(req.url());
    });
    page.on("pageerror", (error) => errors.push(error.message));
    page.on("console", (message) => {
      if (message.type() !== "error") return;
      // Chromium logs a resource error for the real stale-proposal response.
      if (
        message.location().url.endsWith("/decide") &&
        message
          .text()
          .startsWith(
            "Failed to load resource: the server responded with a status of 409",
          )
      )
        return;
      errors.push(message.text());
    });
    try {
      await expect
        .poll(async () => {
          const res = await fetch(origin, { method: "HEAD" }).catch(() => null);
          return res?.status;
        })
        .toBe(200);

      async function api(route, data) {
        const res = await request.fetch(`${origin}/v2/local/${route}`, {
          method: data ? "POST" : "GET",
          headers: { Authorization: `Bearer ${agent}` },
          data,
        });
        expect(res.status(), await res.text()).toBe(200);
        return res.json();
      }

      async function upload(bytes) {
        const res = await request.post(`${origin}/v2/local/attachments`, {
          headers: {
            Authorization: `Bearer ${agent}`,
            "Content-Type": "image/png",
          },
          data: bytes,
        });
        expect(res.status(), await res.text()).toBe(201);
        return (await res.json()).id;
      }

      async function open() {
        await page.goto(origin);
        await page.getByLabel("Human token").fill(human);
        await page.getByRole("button", { name: "Open", exact: true }).click();
        await expect(
          page.getByRole("navigation", { name: "Inbox", exact: true }),
        ).toBeVisible();
      }

      await use({
        api,
        open,
        upload,
        ask: (ask) => api("asks", { idempotency_key: randomUUID(), ...ask }),
      });
      expect(documents).toEqual([origin + "/"]);
      expect(errors).toEqual([]);
    } finally {
      server.kill();
      await exited;
    }
  },
});
