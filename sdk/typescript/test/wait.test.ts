import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { Client, txHash, WangerError, type SignedTx } from "../src/index.js";

// What wait says when the node is slow, new, or has lost the transaction. The node is a small program in here.
const bytes = new TextEncoder().encode("bytes");
const tx: SignedTx = { bytes, hash: txHash(bytes), sender: "wanger1sender", sequence: 7n, timeoutHeight: 20n, signedHeight: 10n, fee: 1n, gasLimit: 1n };
const client = new Client({ chainId: "c", endpoint: "http://node" });
const never = 1e9;
vi.setConfig({ testTimeout: 10_000 });
let node: { height: number; firstBlock: number; sequenceFrom: number; committedAt: number; refusedAt: number; indexAfter: number; growsUntil: number; submitted: string[]; answersHeight: boolean };

beforeEach(() => {
  node = { height: 10, firstBlock: 1, sequenceFrom: never, committedAt: never, refusedAt: never, indexAfter: 0, growsUntil: never, submitted: [], answersHeight: true };
  vi.stubGlobal("fetch", async (url: string, init: RequestInit) => {
    const [status, body] = answer(url, init.body as string | undefined);
    const name = status === 200 ? "x-cosmos-block-height" : "Grpc-Metadata-X-Cosmos-Block-Height";
    return new Response(JSON.stringify(body), { status, headers: node.answersHeight ? { [name]: String(node.height) } : {} });
  });
});
afterEach(() => { vi.unstubAllGlobals(); vi.useRealTimers(); });

function answer(path: string, body?: string): [number, unknown] {
  if (body) {
    node.submitted.push(JSON.parse(body).tx_bytes);
    return [200, { tx_response: { code: 0, codespace: "", raw_log: "" } }];
  }
  if (path.endsWith("/blocks/latest")) {
    return [200, { sdk_block: { header: { height: String(node.height), time: "", chain_id: "c" } } }];
  }
  if (path.includes("/blocks/")) return Number(path.split("/").pop()) >= node.firstBlock ? [200, {}] : [400, { message: "not available" }];
  if (path.includes("/account_info/")) return [200, { info: { account_number: "1", sequence: node.height >= node.sequenceFrom ? "8" : "7" } }];
  node.height = Math.min(node.height + 1, node.growsUntil);
  if (node.refusedAt <= node.height && node.height < node.committedAt) { // without events: it did not use its sequence
    return [200, { tx_response: { code: 32, txhash: tx.hash, height: "11", raw_log: "sequence", events: [] } }];
  }
  if (node.height >= node.committedAt && --node.indexAfter < 0) {
    return [200, { tx_response: { code: 0, txhash: tx.hash, height: String(node.committedAt), gas_used: "1", events: [] } }];
  }
  return [404, { message: "not found" }];
}

const verdict = (ms = 9_000, pollMs = 5) =>
  client.wait(tx, { pollMs, signal: AbortSignal.timeout(ms) }).then(() => "committed", (e) => { if (e instanceof WangerError) return e.code; throw e; });

test.each([true, false])("a slow index is not the end (height in the answer: %s)", async (answersHeight) => {
  Object.assign(node, { answersHeight, committedAt: 13, sequenceFrom: 13, growsUntil: 13, indexAfter: 12 });
  expect(await verdict()).toBe("committed");
});

test("another transaction used the sequence", async () => {
  node.sequenceFrom = 12;
  expect(await verdict(9_000, 400)).toBe("replaced");
  expect(node.height).toBeGreaterThanOrEqual(14);
});

test("the timeout height is past", async () => {
  node.height = 17;
  expect(await verdict()).toBe("expired");
  expect(node.height).toBeGreaterThanOrEqual(22);
});

test.each([[14, "committed"], [never, "replaced"]])("a block that refuses it is not the end (executed at %s: %s)", async (committedAt, end) => {
  Object.assign(node, { refusedAt: 11, committedAt, sequenceFrom: 14 });
  expect(await verdict(9_000, 400)).toBe(end);
});

test.each([12, never])("a node without the old blocks proves nothing (sequence used from %s)", async (sequenceFrom) => {
  Object.assign(node, { height: 18, firstBlock: 15, sequenceFrom });
  expect(await verdict(300)).toBe("uncertain");
});

test("the same bytes are sent again, less and less often", async () => {
  vi.useFakeTimers();
  node.growsUntil = 15;
  const stop = new AbortController();
  const waiting = client.wait(tx, { signal: stop.signal }).catch((e: WangerError) => e.code);
  await vi.advanceTimersByTimeAsync(60_000);
  stop.abort();
  await vi.advanceTimersByTimeAsync(2_000);
  expect(await waiting).toBe("uncertain");
  expect(node.submitted).toEqual(Array(4).fill("Ynl0ZXM=")); // after about 2, 6, 14 and 30 s
});
