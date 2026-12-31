import pickle

import pytest

from wanger_sdk import Key, classify, did_for, is_address, new_mnemonic
from wanger_sdk.key import derive

# The same phrase and address are in the tests of all SDKs.
WORDS = "abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about"
ADDRESS = "wanger19rl4cm2hmr8afy4kldpxz3fka4jguq0aw2j7yd"


def test_keys() -> None:
    key = Key.from_mnemonic(WORDS)
    assert key.address == ADDRESS
    assert repr(key) == f"Key({ADDRESS})"
    assert len(key.sign(b"x")) == 64
    with pytest.raises(TypeError):
        pickle.dumps(key)
    with pytest.raises(ValueError):
        Key.from_mnemonic(WORDS + " about")
    assert len(new_mnemonic().split()) == 24


def test_derivation_with_the_vectors_of_bip32() -> None:
    h = 2**31
    one = bytes.fromhex("000102030405060708090a0b0c0d0e0f")
    assert derive(one, []).hex() == "e8f32e723decf4051aefac8e2c93c9c5b214313817cdb01a1494b917c8436b35"
    assert derive(one, [h, 1]).hex() == "3c6cb8d0f6a264c91ea8b5030fadaa8e538b020f0a387421a12de9319dc93368"
    assert (
        derive(one, [h, 1, 2 + h, 2, 10**9]).hex() == "471b76e389e528d6de6d816857e012c5455051cad6660850e58372a6c3e6e7c8"
    )


def test_addresses_and_codes() -> None:
    assert is_address(ADDRESS)
    assert not is_address(ADDRESS[:-1] + "q")
    assert not is_address("cosmos19rl4cm2hmr8afy4kldpxz3fka4jguq0auqdal4")
    assert classify("sdk", 13) == "insufficient_fee"
    assert classify("assets", 5) == "rejected"
    assert did_for(ADDRESS, bytes(31) + b"\1").startswith("did:wanger:")
