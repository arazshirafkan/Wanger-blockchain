import os
import secrets
import time
from pathlib import Path

import pytest
from coincurve import PrivateKey

from wanger_sdk import Client, Key, Network, WangerError, did_for, msg, new_mnemonic

pytestmark = pytest.mark.skipif("WANGER_REST" not in os.environ, reason="needs a network: make test-sdk")


def test_network() -> None:
    network = Network(os.environ["WANGER_CHAIN_ID"], os.environ["WANGER_REST"])
    home = Path(os.environ["WANGER_HOME"])
    client = Client.connect(network)
    alice, bob = (Key.from_mnemonic((home / f"{n}.mnemonic").read_text()) for n in ("alice", "bob"))

    before = client.balance(alice.address)
    tx = client.sign(bob, [msg.send(bob.address, alice.address, 1000)], memo="sdk")
    assert client.lookup(tx.hash) is None
    for _ in range(3):  # sending the same bytes again pays once
        client.submit(tx)
    assert client.wait(tx).hash == tx.hash
    assert client.balance(alice.address) == before + 1000

    validator = client.query("/cosmos/staking/v1beta1/validators")["validators"][0]["operator_address"]
    client.send(bob, [msg.delegate(bob.address, validator, 1_000_000), msg.withdraw_rewards(bob.address, validator)])
    salt = secrets.token_bytes(32)
    method = {
        "id": "key-1",
        "type": "KEY_TYPE_SECP256K1",
        "public_key": PrivateKey().public_key.format(),
        "assertion": True,
    }
    client.send(bob, [msg.create_did(bob.address, salt, [method])])
    document = client.query(f"/wanger/identity/v1/dids/{did_for(bob.address, salt)}")["document"]
    assert document["controller"] == bob.address

    def fails(code: str, amount: int = 1, key: Key = bob, **options: object) -> None:
        with pytest.raises(WangerError) as error:
            client.send(key, [msg.send(key.address, alice.address, amount)], **options)  # type: ignore[arg-type]
        assert error.value.code == code, error.value

    fails("insufficient_funds", 10**18)
    fails("insufficient_fee", gas_limit=200_000, fee=1)
    fails("fee_too_high", fee=2_000_000)
    fails("failed", 10**18, gas_limit=200_000)
    fails("insufficient_funds", key=Key.from_mnemonic(new_mnemonic()))
    fails("uncertain", timeout=0)
    time.sleep(2)
    first, second = (client.sign(bob, [msg.send(bob.address, alice.address, n)]) for n in (1, 2))
    late = client.sign(bob, [msg.send(bob.address, alice.address, 3)], lifetime=1)
    client.submit(first)
    client.wait(first)
    for call, code in ((client.submit, "sequence_mismatch"), (client.wait, "replaced")):
        with pytest.raises(WangerError) as error:
            call(second)
        assert error.value.code == code
    with pytest.raises(WangerError) as error:
        client.wait(late)
    assert error.value.code in ("expired", "replaced")
    with pytest.raises(WangerError) as error:
        Client.connect(Network("wanger-local-1", network.endpoint))
    assert error.value.code == "wrong_chain"
