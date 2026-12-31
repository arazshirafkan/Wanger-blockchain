import { scryptAsync } from "@noble/hashes/scrypt.js";
import { utf8ToBytes } from "@noble/hashes/utils.js";
import { base64 } from "@scure/base";

/** A secret, encrypted with a password: scrypt and AES-256-GCM from the platform. Safe to store, useless without the password. */
export interface Vault { version: 1; n: number; salt: string; iv: string; data: string }

export const MIN_PASSWORD = 12;
const N = 2 ** 17;

async function keyFrom(password: string, salt: Uint8Array, n: number): Promise<CryptoKey> {
  const raw = await scryptAsync(utf8ToBytes(password.normalize("NFKC")), salt, { N: n, r: 8, p: 1, dkLen: 32, maxmem: 2 ** 28 });
  try {
    return await crypto.subtle.importKey("raw", raw as BufferSource, "AES-GCM", false, ["encrypt", "decrypt"]);
  } finally {
    raw.fill(0);
  }
}

export async function lock(secret: string, password: string): Promise<Vault> {
  if (password.length < MIN_PASSWORD) throw new Error(`the password needs at least ${MIN_PASSWORD} characters`);
  const salt = crypto.getRandomValues(new Uint8Array(16)), iv = crypto.getRandomValues(new Uint8Array(12));
  const key = await keyFrom(password, salt, N);
  const data = await crypto.subtle.encrypt({ name: "AES-GCM", iv }, key, utf8ToBytes(secret) as BufferSource);
  return { version: 1, n: N, salt: base64.encode(salt), iv: base64.encode(iv), data: base64.encode(new Uint8Array(data)) };
}

export async function unlock(vault: Vault, password: string): Promise<string> {
  if (vault.version !== 1 || vault.n < 2 ** 14 || vault.n > 2 ** 18 || (vault.n & (vault.n - 1)) !== 0) throw new Error("unknown vault format");
  const key = await keyFrom(password, base64.decode(vault.salt), vault.n);
  try {
    const data = await crypto.subtle.decrypt({ name: "AES-GCM", iv: base64.decode(vault.iv) as BufferSource }, key, base64.decode(vault.data) as BufferSource);
    return new TextDecoder().decode(data);
  } catch {
    throw new Error("wrong password or damaged vault");
  }
}
