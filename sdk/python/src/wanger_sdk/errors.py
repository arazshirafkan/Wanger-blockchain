from enum import StrEnum


class ErrorCode(StrEnum):
    """The words are the same in all SDKs: docs/architecture/TRANSACTION_LIFECYCLE.md."""

    INSUFFICIENT_FUNDS = "insufficient_funds"
    INSUFFICIENT_FEE = "insufficient_fee"
    SEQUENCE_MISMATCH = "sequence_mismatch"
    MEMPOOL_FULL = "mempool_full"
    FEE_TOO_HIGH = "fee_too_high"
    INVALID_TRANSACTION = "invalid_transaction"
    REJECTED = "rejected"
    FAILED = "failed"
    EXPIRED = "expired"
    REPLACED = "replaced"
    UNCERTAIN = "uncertain"
    """The only end of waiting after which the transaction can still be committed."""
    WRONG_CHAIN = "wrong_chain"
    UNAVAILABLE = "unavailable"


class WangerError(Exception):
    def __init__(self, code: ErrorCode, message: str, tx_hash: str | None = None) -> None:
        super().__init__(f"{code}: {message}" + (f" (transaction {tx_hash})" if tx_hash else ""))
        self.code = code
        self.message = message
        self.tx_hash = tx_hash


_CODES = {
    5: ErrorCode.INSUFFICIENT_FUNDS,
    13: ErrorCode.INSUFFICIENT_FEE,
    20: ErrorCode.MEMPOOL_FULL,
    32: ErrorCode.SEQUENCE_MISMATCH,
}
_INVALID = {2, 4, 6, 7, 8, 9, 10, 12, 18, 21, 30}


def classify(codespace: str, code: int) -> ErrorCode:
    """Translate the answer of a node to a refused transaction."""
    if codespace != "sdk":
        return ErrorCode.REJECTED
    return _CODES.get(code, ErrorCode.INVALID_TRANSACTION if code in _INVALID else ErrorCode.REJECTED)
