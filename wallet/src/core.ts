/** The wallet without its pages: keys, networks and transactions. Nothing in here knows React. */
import { Client, isMnemonic, Key, lock, unlock, WangerError, type PreparedTx, type SignedTx, type Vault } from "@wanger/sdk";

export interface NetworkEntry { name: string; chainId: string; api: string; faucet?: string }

export async function loadNetworks(): Promise<NetworkEntry[]> {
  const list = (await (await fetch("/networks.json")).json()) as NetworkEntry[];
  // Only addresses of this site: a changed file must not lead the wallet elsewhere. The browser enforces it, too.
  return list.filter((n) => /^\/[\w/-]*$/.test(n.api) && (!n.faucet || /^\/[\w/-]*$/.test(n.faucet)));
}

const store = {
  vault: "wanger.vault", accounts: "wanger.accounts", pending: (chainId: string, address: string) => `wanger.pending.${chainId}.${address}`,
};

export const hasWallet = (): boolean => localStorage.getItem(store.vault) !== null;
export const accountCount = (): number => Math.min(20, Math.max(1, Number(localStorage.getItem(store.accounts)) || 1));

/** An unlocked wallet. The recovery phrase is not kept: showing it asks for the password again. */
export class Wallet {
  readonly keys: Key[];
  private constructor(words: string) {
    this.keys = Array.from({ length: accountCount() }, (_, i) => Key.fromMnemonic(words, i));
  }

  static async create(words: string, password: string): Promise<Wallet> {
    const phrase = words.trim().toLowerCase().split(/\s+/).join(" ");
    if (!isMnemonic(phrase)) throw new Error("invalid phrase");
    if (hasWallet()) throw new Error("a wallet exists already"); // never overwrite keys
    localStorage.setItem(store.vault, JSON.stringify(await lock(phrase, password)));
    localStorage.setItem(store.accounts, "1");
    return new Wallet(phrase);
  }

  static async open(password: string): Promise<Wallet> {
    return new Wallet(await Wallet.phrase(password));
  }

  static async phrase(password: string): Promise<string> {
    return unlock(JSON.parse(localStorage.getItem(store.vault) ?? "null") as Vault, password);
  }

  static async addAccount(password: string): Promise<Wallet> {
    const words = await Wallet.phrase(password); // the password first
    localStorage.setItem(store.accounts, String(accountCount() + 1));
    return new Wallet(words);
  }

  static remove(): void {
    for (const key of Object.keys(localStorage)) if (key.startsWith("wanger.")) localStorage.removeItem(key);
  }

  lock(): void {
    for (const key of this.keys) key.destroy();
  }
}

/** The transaction that has not ended yet. It is written before it is sent, so a closed page cannot lead to a second payment. */
export const pending = {
  get(chainId: string, address: string): SignedTx | undefined {
    const text = localStorage.getItem(store.pending(chainId, address));
    if (!text) return undefined;
    const x = JSON.parse(text) as Record<string, string>;
    return {
      bytes: Uint8Array.from(atob(x["bytes"]!), (c) => c.charCodeAt(0)), hash: x["hash"]!, sender: x["sender"]!, sequence: BigInt(x["sequence"]!),
      timeoutHeight: BigInt(x["timeoutHeight"]!), signedHeight: BigInt(x["signedHeight"] ?? 0), fee: BigInt(x["fee"]!), gasLimit: BigInt(x["gasLimit"]!),
    };
  },
  set(chainId: string, tx: SignedTx): void {
    const text = JSON.stringify({ ...tx, bytes: btoa(String.fromCharCode(...tx.bytes)) }, (_, v) => (typeof v === "bigint" ? v.toString() : v));
    localStorage.setItem(store.pending(chainId, tx.sender), text);
  },
  clear: (chainId: string, address: string): void => localStorage.removeItem(store.pending(chainId, address)),
};

export const connect = (n: NetworkEntry): Promise<Client> => Client.connect({ chainId: n.chainId, endpoint: `${location.origin}${n.api}/node` });

export type Outcome = "committed" | "failed" | "expired" | "replaced" | "rejected";

/** Signs, stores and sends. A refusal is thrown and leaves nothing behind. */
export async function signAndSubmit(client: Client, key: Key, prepared: PreparedTx): Promise<SignedTx> {
  const tx = client.signPrepared(key, prepared);
  pending.set(client.chainId, tx);
  try {
    await client.submit(tx);
  } catch (error) {
    // Not known: it may have arrived. follow() finds out.
    if (error instanceof WangerError && (error.code === "unavailable" || error.code === "mempool_full")) return tx;
    pending.clear(client.chainId, tx.sender);
    throw error;
  }
  return tx;
}

/** Waits for the end of a transaction, however long it takes. */
export async function follow(client: Client, tx: SignedTx, signal: AbortSignal): Promise<Outcome | undefined> {
  let outcome: Outcome;
  try {
    await client.wait(tx, { signal });
    outcome = "committed";
  } catch (error) {
    if (!(error instanceof WangerError)) throw error;
    if (error.code !== "failed" && error.code !== "expired" && error.code !== "replaced") return undefined; // uncertain
    outcome = error.code;
  }
  pending.clear(client.chainId, tx.sender);
  return outcome;
}
