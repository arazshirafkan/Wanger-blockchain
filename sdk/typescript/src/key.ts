import { secp256k1 } from "@noble/curves/secp256k1.js";
import { ripemd160 } from "@noble/hashes/legacy.js";
import { sha256 } from "@noble/hashes/sha2.js";
import { bech32 } from "@scure/base";
import { HDKey } from "@scure/bip32";
import { generateMnemonic, mnemonicToSeedSync, validateMnemonic } from "@scure/bip39";
import { wordlist } from "@scure/bip39/wordlists/english.js";

export const PREFIX = "wanger";
export const COIN_TYPE = 118;

/** 24 new words. Whoever has them has the accounts. */
export const newMnemonic = (): string => generateMnemonic(wordlist, 256);

export const isMnemonic = (words: string): boolean => validateMnemonic(words, wordlist);

/** Signs for one account. The private key cannot be read from outside and does not appear in logs or JSON. */
export class Key {
  readonly #secret: Uint8Array;
  readonly publicKey: Uint8Array;
  readonly address: string;

  private constructor(secret: Uint8Array) {
    this.#secret = secret;
    this.publicKey = secp256k1.getPublicKey(secret, true);
    this.address = bech32.encode(PREFIX, bech32.toWords(ripemd160(sha256(this.publicKey))));
  }

  /** Derives account number index: m/44'/118'/0'/0/index. */
  static fromMnemonic(words: string, index = 0): Key {
    const phrase = words.trim().toLowerCase().split(/\s+/).join(" ");
    if (!isMnemonic(phrase)) throw new Error("the recovery phrase is not valid");
    const node = HDKey.fromMasterSeed(mnemonicToSeedSync(phrase)).derive(`m/44'/${COIN_TYPE}'/0'/0/${index}`);
    if (!node.privateKey) throw new Error("the key cannot be derived");
    return new Key(node.privateKey);
  }

  /** ECDSA over SHA-256, 64 bytes, low s. */
  sign(bytes: Uint8Array): Uint8Array {
    return secp256k1.sign(bytes, this.#secret);
  }

  /** Overwrites the private key. The object cannot sign afterwards. */
  destroy(): void {
    this.#secret.fill(0);
  }
}

/** Checks an address and returns its 20 or 32 bytes. */
export function addressBytes(address: string, prefix = PREFIX): Uint8Array {
  const decoded = bech32.decodeToBytes(address);
  if (decoded.prefix !== prefix) throw new Error(`the address does not start with ${prefix}1`);
  if (decoded.bytes.length !== 20 && decoded.bytes.length !== 32) throw new Error("the address has a wrong length");
  return decoded.bytes;
}

export function isAddress(address: string, prefix = PREFIX): boolean {
  try {
    addressBytes(address, prefix);
    return true;
  } catch {
    return false;
  }
}
