import { inspect } from "node:util";
import { secp256k1 } from "@noble/curves/secp256k1.js";
import { describe, expect, test } from "vitest";
import { classify, isAddress, Key, lock, newMnemonic, unlock } from "../src/index.js";

// The same phrase and address are in the tests of all SDKs.
const words = "abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about";
const address = "wanger19rl4cm2hmr8afy4kldpxz3fka4jguq0aw2j7yd";

describe("keys", () => {
  test("derive the same account as the other SDKs", () => expect(Key.fromMnemonic(words).address).toBe(address));
  test("refuse a wrong phrase", () => expect(() => Key.fromMnemonic(words + " about")).toThrow());
  test("sign and forget", () => {
    const key = Key.fromMnemonic(newMnemonic()), data = new TextEncoder().encode("x");
    expect(secp256k1.verify(key.sign(data), data, key.publicKey)).toBe(true);
    expect(inspect(key) + JSON.stringify(key)).not.toContain("secret");
    key.destroy();
    expect(() => key.sign(data)).toThrow();
  });
  test("addresses", () => {
    expect(isAddress(address)).toBe(true);
    expect(isAddress(address.replace("w2j7yd", "w2j7yc"))).toBe(false);
    expect(isAddress("cosmos19rl4cm2hmr8afy4kldpxz3fka4jguq0auqdal4")).toBe(false);
  });
});

test("error codes", () => {
  expect(classify("sdk", 13)).toBe("insufficient_fee");
  expect(classify("sdk", 32)).toBe("sequence_mismatch");
  expect(classify("assets", 5)).toBe("rejected");
});

test("vault", { timeout: 30_000 }, async () => {
  const vault = await lock(words, "correct horse battery");
  expect(JSON.stringify(vault)).not.toContain("abandon");
  expect(await unlock(vault, "correct horse battery")).toBe(words);
  await expect(unlock(vault, "correct horse batterz")).rejects.toThrow("wrong password");
  await expect(unlock({ ...vault, data: "AAAA" + vault.data.slice(4) }, "correct horse battery")).rejects.toThrow();
  await expect(unlock({ ...vault, n: 2 ** 30 }, "x")).rejects.toThrow("format");
  await expect(lock(words, "short")).rejects.toThrow("12");
});
