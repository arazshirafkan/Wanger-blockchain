/** The words are the same in all SDKs: docs/architecture/TRANSACTION_LIFECYCLE.md. */
export type ErrorCode =
  | "insufficient_funds" | "insufficient_fee" | "sequence_mismatch" | "mempool_full" | "fee_too_high"
  | "invalid_transaction" | "rejected" | "failed" | "expired" | "replaced"
  /** The only end of waiting after which the transaction can still be committed. */
  | "uncertain"
  | "wrong_chain" | "unavailable";

export class WangerError extends Error {
  override name = "WangerError";
  constructor(readonly code: ErrorCode, message: string, readonly hash?: string, options?: ErrorOptions) {
    super(message, options);
  }
}

const sdkCodes: Record<number, ErrorCode> = { 5: "insufficient_funds", 13: "insufficient_fee", 32: "sequence_mismatch", 20: "mempool_full" };
const invalid = new Set([2, 4, 6, 7, 8, 9, 10, 12, 18, 21, 30]);

/** Translates the answer of a node to a refused transaction. */
export function classify(codespace: string, code: number): ErrorCode {
  if (codespace !== "sdk") return "rejected";
  return sdkCodes[code] ?? (invalid.has(code) ? "invalid_transaction" : "rejected");
}
