import { create, fromBinary, toBinary } from "@bufbuild/protobuf";
import { anyPack, type Any } from "@bufbuild/protobuf/wkt";
import { sha256 } from "@noble/hashes/sha2.js";
import { bytesToHex } from "@noble/hashes/utils.js";
import { base64 } from "@scure/base";
import { PubKeySchema } from "./gen/cosmos/crypto/secp256k1/keys_pb.js";
import { SignMode } from "./gen/cosmos/tx/signing/v1beta1/signing_pb.js";
import { AuthInfoSchema, SignDocSchema, TxBodySchema, TxRawSchema } from "./gen/cosmos/tx/v1beta1/tx_pb.js";
import { classify, WangerError } from "./errors.js";
import type { Key } from "./key.js";
import { DENOM } from "./messages.js";

export interface Network {
  chainId: string;
  /** REST address of a node or of a gateway with /node at the end, for example http://127.0.0.1:1317. */
  endpoint: string;
}

/** Only test networks exist. */
export const LOCAL: Network = { chainId: "wanger-local-1", endpoint: "http://127.0.0.1:1317" };

export interface SignOptions {
  /** Public for ever. */
  memo?: string;
  /** Default: simulate and add 30% and 20,000. */
  gasLimit?: bigint;
  /** In uwang. Default: the floor of the chain for the gas limit. */
  fee?: bigint;
  /** Protects against a surprise. Default: 1 WANG. */
  maxFee?: bigint;
  /** In blocks. Default: 60. */
  lifetime?: bigint;
  /** Pays the fee, if it gave an allowance. */
  granter?: string;
}

/** Complete, but not signed. unsigned is the transaction without its signature: decodeTx shows what a user is asked to sign. */
export interface PreparedTx {
  unsigned: Uint8Array;
  sender: string;
  accountNumber: bigint;
  sequence: bigint;
  timeoutHeight: bigint;
  /** The chain was here when it was made: no earlier block can have it. */
  signedHeight: bigint;
  fee: bigint;
  gasLimit: bigint;
}

/** Ready to be sent, now or later. Store it before sending it if the program may stop. */
export interface SignedTx {
  bytes: Uint8Array;
  hash: string;
  sender: string;
  sequence: bigint;
  timeoutHeight: bigint;
  /** The chain was here when it was made: no earlier block can have it. */
  signedHeight: bigint;
  fee: bigint;
  gasLimit: bigint;
}

export interface TxEvent { type: string; attributes: { key: string; value: string }[] }
export interface TxResult { hash: string; height: bigint; gasUsed: bigint; events: TxEvent[] }

/** The hash under which the chain knows a transaction. */
export const txHash = (bytes: Uint8Array): string => bytesToHex(sha256(bytes)).toUpperCase();

const sleep = (ms: number, signal?: AbortSignal) =>
  new Promise<void>((resolve) => {
    const done = () => { clearTimeout(timer); signal?.removeEventListener("abort", done); resolve(); };
    const timer = setTimeout(done, ms);
    signal?.addEventListener("abort", done, { once: true });
    if (signal?.aborted) done();
  });

/** height: of the node when it answered, 0n if the answer does not say. */
interface HttpAnswer { status: number; body: any; height: bigint }

/**
 * How far a node must be ahead of a block before "not found" means that the block does not have a transaction: a node indexes a
 * block while it already works on the next one.
 */
const INDEX_LAG = 2n;

/**
 * Whether a transaction used its sequence and paid its fee. A block can also have one that was refused before that, for example
 * because the one before it was lost. That one did nothing, and a later block can still execute the same bytes.
 */
const charged = (events: { type: string; attributes: { key: string }[] }[] = []) =>
  events.some((e) => e.type === "tx" && e.attributes.some((a) => a.key === "acc_seq"));

/** Transactions of one account must be sent one after the other. */
export class Client {
  readonly chainId: string;
  readonly #endpoint: string;
  readonly #timeout: number;

  constructor(network: Network, options: { timeoutMs?: number } = {}) {
    this.chainId = network.chainId;
    this.#endpoint = network.endpoint.replace(/\/+$/, "");
    this.#timeout = options.timeoutMs ?? 10_000;
  }

  /** Connects and checks that the node belongs to the chain. */
  static async connect(network: Network, options?: { timeoutMs?: number }): Promise<Client> {
    const client = new Client(network, options);
    const { chainId } = await client.latestBlock();
    if (chainId !== network.chainId) throw new WangerError("wrong_chain", `the node belongs to ${chainId}, not to ${network.chainId}`);
    return client;
  }

  async #http(path: string, body?: unknown): Promise<HttpAnswer> {
    let status: number, text: string, height: bigint;
    try {
      const res = await fetch(this.#endpoint + path, {
        signal: AbortSignal.timeout(this.#timeout),
        ...(body === undefined ? {} : { method: "POST", headers: { "content-type": "application/json" }, body: JSON.stringify(body) }),
      });
      status = res.status;
      const header = res.headers.get("x-cosmos-block-height") ?? res.headers.get("grpc-metadata-x-cosmos-block-height") ?? "";
      height = /^\d{1,18}$/.test(header) ? BigInt(header) : 0n;
      text = await res.text();
    } catch (cause) {
      throw new WangerError("unavailable", "the node does not answer", undefined, { cause });
    }
    try {
      return { status, body: JSON.parse(text), height };
    } catch (cause) {
      throw new WangerError("unavailable", `the node answered ${status} without JSON`, undefined, { cause });
    }
  }

  /** Any query of the REST interface. Numbers of 64 bits arrive as strings. */
  async query<T = any>(path: string): Promise<T> {
    const { status, body } = await this.#http(path);
    if (status !== 200) throw new WangerError("unavailable", `${status}: ${body.message ?? "no reason given"}`);
    return body as T;
  }

  async latestBlock(): Promise<{ height: bigint; time: string; chainId: string }> {
    const { header } = (await this.query("/cosmos/base/tendermint/v1beta1/blocks/latest")).sdk_block;
    return { height: BigInt(header.height), time: header.time, chainId: header.chain_id };
  }

  /** The free balance in uwang. */
  async balance(address: string): Promise<bigint> {
    return BigInt((await this.query(`/cosmos/bank/v1beta1/balances/${encodeURIComponent(address)}/by_denom?denom=${DENOM}`)).balance.amount);
  }

  /** Numbers can be larger than Number.MAX_SAFE_INTEGER. */
  async account(address: string): Promise<{ number: bigint; sequence: bigint }> {
    const { number, sequence } = await this.#accountAt(address);
    return { number, sequence };
  }

  async #accountAt(address: string): Promise<{ number: bigint; sequence: bigint; height: bigint }> {
    const { status, body, height } = await this.#http(`/cosmos/auth/v1beta1/account_info/${encodeURIComponent(address)}`);
    if (status === 404) throw new WangerError("insufficient_funds", "the account does not exist yet: send tokens to it first");
    if (status !== 200) throw new WangerError("unavailable", `${status}: ${body.message}`);
    return { number: BigInt(body.info.account_number ?? 0), sequence: BigInt(body.info.sequence ?? 0), height };
  }

  /** The fee for a gas limit at the floor of the chain, rounded up. */
  async feeFor(gasLimit: bigint): Promise<bigint> {
    const price: string = (await this.query("/wanger/fees/v1/params")).params.min_gas_price.amount;
    const [whole = "0", part = ""] = price.split(".");
    const scaled = BigInt(whole + part.padEnd(18, "0").slice(0, 18)) * gasLimit;
    const one = 10n ** 18n;
    return (scaled + one - 1n) / one;
  }

  /** Builds a transaction for an account. It needs no private key. */
  async prepare(account: Pick<Key, "address" | "publicKey">, messages: Any[], options: SignOptions = {}): Promise<PreparedTx> {
    const [{ number, sequence }, { height }] = await Promise.all([this.account(account.address), this.latestBlock()]);
    const timeoutHeight = height + (options.lifetime ?? 60n);
    const bodyBytes = toBinary(TxBodySchema, create(TxBodySchema, { messages, memo: options.memo ?? "", timeoutHeight }));
    const publicKey = anyPack(PubKeySchema, create(PubKeySchema, { key: account.publicKey }));
    publicKey.typeUrl = "/" + PubKeySchema.typeName;
    const authInfo = (gasLimit: bigint, fee: bigint) =>
      toBinary(AuthInfoSchema, create(AuthInfoSchema, {
        signerInfos: [{ publicKey, sequence, modeInfo: { sum: { case: "single", value: { mode: SignMode.DIRECT } } } }],
        fee: { amount: fee > 0n ? [{ denom: DENOM, amount: fee.toString() }] : [], gasLimit, granter: options.granter ?? "" },
      }));
    const encode = (authInfoBytes: Uint8Array, ...signatures: Uint8Array[]) =>
      toBinary(TxRawSchema, create(TxRawSchema, { bodyBytes, authInfoBytes, signatures }));

    let gasLimit = options.gasLimit;
    if (gasLimit === undefined) {
      const used = await this.#simulate(encode(authInfo(0n, 0n), new Uint8Array(0)));
      gasLimit = used + (used * 3n) / 10n + 20_000n;
    }
    const fee = options.fee ?? (await this.feeFor(gasLimit));
    const maxFee = options.maxFee ?? 1_000_000n;
    if (fee > maxFee) throw new WangerError("fee_too_high", `the fee of ${fee} uwang is above the limit of ${maxFee}`);

    return { unsigned: encode(authInfo(gasLimit, fee)), sender: account.address, accountNumber: number, sequence, timeoutHeight, signedHeight: height, fee, gasLimit };
  }

  /** Signs exactly the prepared bytes. */
  signPrepared(key: Key, tx: PreparedTx): SignedTx {
    if (key.address !== tx.sender) throw new Error("the transaction is for another account");
    const { bodyBytes, authInfoBytes } = fromBinary(TxRawSchema, tx.unsigned);
    const doc = create(SignDocSchema, { bodyBytes, authInfoBytes, chainId: this.chainId, accountNumber: tx.accountNumber });
    const signatures = [key.sign(toBinary(SignDocSchema, doc))];
    const bytes = toBinary(TxRawSchema, create(TxRawSchema, { bodyBytes, authInfoBytes, signatures }));
    const { sender, sequence, timeoutHeight, signedHeight, fee, gasLimit } = tx;
    return { bytes, hash: txHash(bytes), sender, sequence, timeoutHeight, signedHeight, fee, gasLimit };
  }

  /** Builds and signs a transaction but does not send it. */
  async sign(key: Key, messages: Any[], options: SignOptions = {}): Promise<SignedTx> {
    return this.signPrepared(key, await this.prepare(key, messages, options));
  }

  async #simulate(bytes: Uint8Array): Promise<bigint> {
    const { status, body } = await this.#http("/cosmos/tx/v1beta1/simulate", { tx_bytes: base64.encode(bytes) });
    if (status === 200) return BigInt(body.gas_info.gas_used);
    const text: string = body.message ?? `the node answered ${status}`;
    if (text.includes("insufficient funds")) throw new WangerError("insufficient_funds", text);
    throw new WangerError(status === 429 || status === 502 || status === 503 ? "unavailable" : "invalid_transaction", text);
  }

  /** Sends the transaction once. No error means that a node accepted it, not that it is in a block. */
  async submit(tx: SignedTx): Promise<void> {
    const { status, body } = await this.#http("/cosmos/tx/v1beta1/txs", { tx_bytes: base64.encode(tx.bytes), mode: "BROADCAST_MODE_SYNC" });
    const res = body.tx_response;
    if (status !== 200 || !res) {
      const text: string = body.message ?? `the node answered ${status}`;
      throw new WangerError(text.includes("mempool is full") ? "mempool_full" : "unavailable", text, tx.hash);
    }
    if (res.code === 0 || (res.codespace === "sdk" && res.code === 19)) return;
    throw new WangerError(classify(res.codespace, res.code), res.raw_log, tx.hash);
  }

  /** The result of a transaction, or undefined if the node knows no block with it. Throws "failed" if its message failed. */
  async lookup(hash: string): Promise<TxResult | undefined> {
    return (await this.#lookupAt(hash)).result;
  }

  async #lookupAt(hash: string): Promise<{ result?: TxResult; height: bigint }> {
    const { status, body, height } = await this.#http(`/cosmos/tx/v1beta1/txs/${encodeURIComponent(hash)}`);
    if (status === 404) return { height };
    if (status !== 200) throw new WangerError("unavailable", `${status}: ${body.message}`);
    const r = body.tx_response;
    if (r.code !== 0 && !charged(r.events)) return { height };
    if (r.code !== 0) throw new WangerError("failed", r.raw_log, r.txhash);
    return { height, result: { hash: r.txhash, height: BigInt(r.height), gasUsed: BigInt(r.gas_used), events: r.events } };
  }

  /**
   * Follows a submitted transaction to its end and sends the same bytes again while it is in no block.
   * When signal aborts, it throws "uncertain": the transaction can still be committed until its timeout height.
   *
   * "expired" and "replaced" allow the caller to pay again, so they need proof: the node that does not find the transaction must
   * have all blocks since it was signed and be past every block that could have it.
   */
  async wait(tx: SignedTx, options: { signal?: AbortSignal; pollMs?: number } = {}): Promise<TxResult> {
    // Each round is one small question. When a network is overloaded, thousands wait at once, and they must not make it worse.
    let poll = options.pollMs ?? 1_000, pause = 2_000, next = Date.now() + pause; // look at the account and send again
    let usedAt = 0n; // the node had the sequence in use at this height
    while (!options.signal?.aborted) {
      try {
        let { result, height } = await this.#lookupAt(tx.hash);
        if (!result && height === 0n) { // the node does not say its height: ask, and look once more, because it may have a new block now
          height = (await this.latestBlock()).height;
          result = (await this.#lookupAt(tx.hash)).result;
        }
        if (result) return result;
        let end: WangerError | undefined;
        if (usedAt > 0n && height >= usedAt + INDEX_LAG) end = new WangerError("replaced", "another transaction used its sequence", tx.hash);
        else if (tx.timeoutHeight > 0n && height >= tx.timeoutHeight + INDEX_LAG) {
          end = new WangerError("expired", `in no block up to height ${tx.timeoutHeight}`, tx.hash);
        }
        if (end) {
          // A node that began with a snapshot does not know the blocks before it. Then this throws "unavailable": no proof.
          await this.query(`/cosmos/base/tendermint/v1beta1/blocks/${tx.signedHeight > 0n ? tx.signedHeight : 1n}`);
          throw end;
        }
        if (usedAt === 0n && Date.now() > next) {
          const account = await this.#accountAt(tx.sender);
          if (account.sequence > tx.sequence) usedAt = account.height > height ? account.height : height;
          else {
            pause = Math.min(2 * pause, 60_000);
            next = Date.now() + pause;
            // The block decides, not the answer to this.
            if (tx.timeoutHeight === 0n || height < tx.timeoutHeight) await this.submit(tx).catch(() => undefined);
          }
        }
      } catch (error) {
        if (!(error instanceof WangerError) || error.code !== "unavailable") throw error;
      }
      await sleep(poll, options.signal);
      if (options.pollMs === undefined) poll = Math.min(poll * 1.25, 5_000);
    }
    throw new WangerError("uncertain", `it can still be committed until height ${tx.timeoutHeight}`, tx.hash);
  }

  /** Signs, submits and waits. After "uncertain" call wait or lookup with the hash; do not send again. */
  async send(key: Key, messages: Any[], options: SignOptions & { signal?: AbortSignal } = {}): Promise<TxResult> {
    const tx = await this.sign(key, messages, options);
    try {
      await this.submit(tx);
    } catch (error) {
      if (!(error instanceof WangerError) || (error.code !== "mempool_full" && error.code !== "unavailable")) throw error;
    }
    return this.wait(tx, options.signal ? { signal: options.signal } : {});
  }
}
