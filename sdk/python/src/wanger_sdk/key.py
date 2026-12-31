import hashlib
import hmac

from bech32 import bech32_decode, bech32_encode, convertbits
from coincurve import PrivateKey
from mnemonic import Mnemonic

PREFIX = "wanger"
COIN_TYPE = 118
_HARDENED = 2**31
_words = Mnemonic("english")


def new_mnemonic() -> str:
    """Return 24 new words. Whoever has them has the accounts."""
    return _words.generate(256)


def derive(seed: bytes, path: list[int]) -> bytes:
    """Derive a private key as BIP-32 says. The arithmetic on the curve is libsecp256k1's."""
    raw = hmac.digest(b"Bitcoin seed", seed, "sha512")
    key, chain = PrivateKey(raw[:32]), raw[32:]
    for index in path:
        parent = b"\0" + key.secret if index >= _HARDENED else key.public_key.format()
        raw = hmac.digest(chain, parent + index.to_bytes(4, "big"), "sha512")
        key, chain = key.add(raw[:32]), raw[32:]
    return key.secret


class Key:
    """Signs for one account. The private key does not appear in logs."""

    def __init__(self, secret: bytes) -> None:
        self.__key = PrivateKey(secret)
        self.public_key: bytes = self.__key.public_key.format()
        raw = hashlib.new("ripemd160", hashlib.sha256(self.public_key).digest(), usedforsecurity=False).digest()
        self.address: str = bech32_encode(PREFIX, convertbits(raw, 8, 5) or [])

    @classmethod
    def from_mnemonic(cls, words: str, index: int = 0) -> "Key":
        """Derive account number index: m/44'/118'/0'/0/index."""
        phrase = " ".join(words.lower().split())
        if not _words.check(phrase):
            raise ValueError("the recovery phrase is not valid")
        path = [44 + _HARDENED, COIN_TYPE + _HARDENED, _HARDENED, 0, index]
        return cls(derive(Mnemonic.to_seed(phrase), path))

    def sign(self, data: bytes) -> bytes:
        """ECDSA over SHA-256, 64 bytes, low s."""
        return self.__key.sign_recoverable(data)[:64]

    def __repr__(self) -> str:
        return f"Key({self.address})"

    def __getstate__(self) -> object:
        raise TypeError("a key cannot be pickled")


def address_bytes(address: str, prefix: str = PREFIX) -> bytes:
    """Check an address and return its 20 or 32 bytes."""
    found, data = bech32_decode(address)
    raw = convertbits(data, 5, 8, False) if data is not None else None
    if found != prefix or raw is None or len(raw) not in (20, 32):
        raise ValueError(f"not an address that starts with {prefix}1")
    return bytes(raw)


def is_address(address: str, prefix: str = PREFIX) -> bool:
    try:
        address_bytes(address, prefix)
    except ValueError:
        return False
    return True
