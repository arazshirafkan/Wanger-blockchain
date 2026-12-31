import { mkdtempSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { defineConfig } from "@playwright/test";

const env = process.env as Record<string, string>;
const root = join(import.meta.dirname, "../..");
const node = `--chain-id ${env.WANGER_CHAIN_ID} --grpc ${env.WANGER_GRPC}`;
const data = env.WEB_DATA ??= mkdtempSync(join(tmpdir(), "web-"));

/** Run it with scripts/test_web.sh: the pages, gateway and faucet of this repository against a real network. */
export default defineConfig({
  testDir: ".",
  timeout: 200_000,
  workers: 1,
  fullyParallel: false,
  use: { actionTimeout: 15_000, trace: "retain-on-failure", viewport: { width: 1100, height: 800 }, locale: "en-US" },
  webServer: env.WALLET_URL ? [] : [
    { url: "http://127.0.0.1:8180/readyz", command: `${root}/build/wanger-gateway serve ${node} --db ${data}/g.db --listen 127.0.0.1:8180 --metrics 127.0.0.1:8182 --rate 200 --rpc ${env.WANGER_RPC} --rest ${env.WANGER_REST}` },
    { url: "http://127.0.0.1:8181/healthz", command: `${root}/build/wanger-faucet ${node} --db ${data}/f.db --listen 127.0.0.1:8181 --per-client 50 --amount 100000000 --mnemonic-file ${env.WANGER_HOME}/bob.mnemonic` },
    ...["explorer", "wallet"].map((app, i) => ({
      url: `http://127.0.0.1:${4101 + i}/`, command: `npx vite preview --host 127.0.0.1 --port ${4101 + i} --strictPort`, cwd: join(root, app),
      env: { GATEWAY: "http://127.0.0.1:8180", FAUCET: "http://127.0.0.1:8181" },
    })),
  ],
});
