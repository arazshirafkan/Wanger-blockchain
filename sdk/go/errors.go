package wanger

import (
	"errors"
	"fmt"
)

// Code says what happened, with the same words as in the other SDKs (docs/architecture/TRANSACTION_LIFECYCLE.md).
type Code string

const (
	InsufficientFunds  Code = "insufficient_funds"
	InsufficientFee    Code = "insufficient_fee"
	SequenceMismatch   Code = "sequence_mismatch"
	MempoolFull        Code = "mempool_full"
	FeeTooHigh         Code = "fee_too_high"
	InvalidTransaction Code = "invalid_transaction"
	Rejected           Code = "rejected"
	Failed             Code = "failed"
	Expired            Code = "expired"
	Replaced           Code = "replaced"
	// Uncertain is the only end of waiting after which the transaction can still be committed.
	Uncertain   Code = "uncertain"
	WrongChain  Code = "wrong_chain"
	Unavailable Code = "unavailable"
)

// Error is returned by every method that talks to a node.
type Error struct {
	Code    Code
	Message string
	// Hash is the transaction, if there is one.
	Hash  string
	cause error
}

func (e *Error) Error() string {
	if e.Hash != "" {
		return fmt.Sprintf("%s: %s (transaction %s)", e.Code, e.Message, e.Hash)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

func (e *Error) Unwrap() error { return e.cause }

// CodeOf returns the code of an error of this package, or "".
func CodeOf(err error) Code {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

// Classify translates the answer of a node to a refused transaction.
func Classify(codespace string, code uint32) Code {
	if codespace != "sdk" {
		return Rejected
	}
	switch code {
	case 5:
		return InsufficientFunds
	case 13:
		return InsufficientFee
	case 32:
		return SequenceMismatch
	case 20:
		return MempoolFull
	case 2, 4, 6, 7, 8, 9, 10, 12, 18, 21, 30:
		return InvalidTransaction
	}
	return Rejected
}

const alreadyInMempool = 19
