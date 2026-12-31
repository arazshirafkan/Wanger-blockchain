/**
 * Credentials that never touch the chain: SD-JWT (RFC 9901) with Ed25519 keys. The chain only supplies the public key of
 * the issuer and the answer whether a credential was revoked. A credential says what an issuer claims. It is no legal proof
 * of identity.
 */
import { ed25519 } from "@noble/curves/ed25519.js";
import { sha256 } from "@noble/hashes/sha2.js";
import { bytesToHex, hexToBytes, randomBytes, utf8ToBytes } from "@noble/hashes/utils.js";
import { base64, base64urlnopad } from "@scure/base";
import { SdJwtVcInstance } from "@sd-jwt/sd-jwt-vc";
import type { Client } from "./client.js";

const hasher = (data: string | ArrayBuffer) => sha256(typeof data === "string" ? utf8ToBytes(data) : new Uint8Array(data));
const base = { hasher, hashAlg: "sha-256" as const, saltGenerator: (n: number) => base64urlnopad.encode(randomBytes(Math.max(n, 16))) };
const signer = (secret: Uint8Array) => (data: string) => base64urlnopad.encode(ed25519.sign(utf8ToBytes(data), secret));
const verify = (data: string, sig: string, publicKey: Uint8Array) => {
  try {
    return ed25519.verify(base64urlnopad.decode(sig), utf8ToBytes(data), publicKey, { zip215: false });
  } catch {
    return false; // a malformed signature is an invalid one
  }
};

export interface CredentialKey { secret: Uint8Array; publicKey: Uint8Array }
export function newCredentialKey(): CredentialKey {
  const { secretKey, publicKey } = ed25519.keygen();
  return { secret: secretKey, publicKey };
}

export interface Issue {
  issuer: { did: string; keyId: string; secret: Uint8Array };
  /** The holder proves with this key that a presentation is theirs. */
  holder: Uint8Array;
  type: string;
  /** Everything in here can be disclosed or hidden one by one. */
  claims: Record<string, unknown>;
  expiresAt: Date;
}

const reserved = ["iss", "vct", "iat", "exp", "nbf", "cnf", "sub", "aud", "status", "revocation_id"];

/** The issuer keeps revocationId: it is needed to revoke. */
export async function issueCredential(o: Issue): Promise<{ credential: string; revocationId: string }> {
  const clash = Object.keys(o.claims).find((name) => reserved.includes(name));
  if (clash) throw new Error(`the claim name ${clash} is reserved`);
  const revocationId = bytesToHex(randomBytes(32));
  const jwt = new SdJwtVcInstance({ ...base, signer: signer(o.issuer.secret), signAlg: "EdDSA" });
  const credential = await jwt.issue(
    {
      ...o.claims, iss: o.issuer.did, vct: o.type, iat: Math.floor(Date.now() / 1000), exp: Math.floor(o.expiresAt.getTime() / 1000),
      cnf: { jwk: { kty: "OKP", crv: "Ed25519", x: base64urlnopad.encode(o.holder) } }, revocation_id: revocationId,
    },
    { _sd: Object.keys(o.claims) as never[] },
    { header: { kid: `${o.issuer.did}#${o.issuer.keyId}` } },
  );
  return { credential, revocationId };
}

/** What goes on the chain when a credential is revoked. It says nothing about the credential to others. */
export const revocationCommitment = (revocationId: string): Uint8Array => sha256(hexToBytes(revocationId));

/** The holder shows only the listed claims, to one verifier, once. */
export async function presentCredential(
  credential: string, disclose: string[], to: { audience: string; nonce: string }, holderSecret: Uint8Array,
): Promise<string> {
  const jwt = new SdJwtVcInstance({ ...base, kbSigner: signer(holderSecret), kbSignAlg: "EdDSA" });
  return jwt.present(credential, Object.fromEntries(disclose.map((name) => [name, true])), {
    kb: { payload: { iat: Math.floor(Date.now() / 1000), aud: to.audience, nonce: to.nonce } },
  });
}

export interface Verified { issuer: string; type: string; claims: Record<string, unknown> }

/**
 * Checks signature, key binding, audience, nonce, dates and revocation; throws if anything is wrong or cannot be checked.
 * The caller decides which issuers it trusts for this type.
 */
export async function verifyPresentation(
  client: Client, presentation: string, expected: { audience: string; nonce: string; type: string; issuers: string[] },
): Promise<Verified> {
  let issuerKey: Uint8Array | undefined;
  const jwt = new SdJwtVcInstance({
    ...base,
    verifier: (data: string, sig: string) => issuerKey !== undefined && verify(data, sig, issuerKey),
    kbVerifier: (data: string, sig: string, payload: any) => {
      const jwk = payload.cnf?.jwk;
      return jwk?.kty === "OKP" && jwk.crv === "Ed25519" && typeof jwk.x === "string" && verify(data, sig, base64urlnopad.decode(jwk.x));
    },
  });
  const decoded = await jwt.decode(presentation);
  const [did, keyId] = String(decoded.jwt?.header?.["kid"]).split("#");
  if (!did || !keyId || !expected.issuers.includes(did)) throw new Error("the issuer is not trusted");
  const { document } = await client.query(`/wanger/identity/v1/dids/${encodeURIComponent(did)}`);
  if (document.deactivated) throw new Error("the issuer is deactivated");
  const method = document.methods.find((m: any) => m.id === keyId);
  if (!method?.assertion || method.type !== "KEY_TYPE_ED25519") throw new Error("the key may not issue credentials");
  issuerKey = base64.decode(method.public_key);

  const { payload, kb } = await jwt.verify(presentation, {
    keyBindingNonce: expected.nonce, expectedKeyBindingAudience: expected.audience, keyBindingMaxAgeSeconds: 300, skewSeconds: 60,
    expectedIssuer: did, expectedVct: expected.type, allowedIssuerAlgorithms: ["EdDSA"], allowedKeyBindingAlgorithms: ["EdDSA"],
    requiredClaimKeys: ["exp", "cnf", "revocation_id"],
  });
  if (!kb) throw new Error("the holder did not prove possession");
  const id = payload["revocation_id"];
  if (typeof id !== "string" || !/^[0-9a-f]{64}$/.test(id)) throw new Error("the credential cannot be checked for revocation");
  const { revoked } = await client.query(`/wanger/identity/v1/dids/${encodeURIComponent(did)}/revocations/${bytesToHex(revocationCommitment(id))}`);
  if (revoked) throw new Error("the credential was revoked");
  const claims = Object.fromEntries(Object.entries(payload).filter(([name]) => !reserved.includes(name)));
  return { issuer: did, type: expected.type, claims };
}
