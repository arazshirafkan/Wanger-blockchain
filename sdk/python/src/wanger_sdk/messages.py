"""Messages of the chain. Amounts are in uwang; 1 WANG is 1,000,000 uwang.

The message definitions are compiled from chain/proto into *.binpb files. They live in a pool of their own, so other
packages that also contain Cosmos messages cannot get in the way.
"""

import hashlib
from importlib import resources
from typing import Any

from google.protobuf import any_pb2, descriptor_pb2, descriptor_pool, message_factory
from google.protobuf.message import Message

from .key import address_bytes

DENOM = "uwang"

_pool = descriptor_pool.DescriptorPool()
_seen: set[str] = set()
for _name in ("cosmos.binpb", "wanger.binpb"):
    _files = descriptor_pb2.FileDescriptorSet.FromString(resources.files(__package__).joinpath(_name).read_bytes())
    for _file in _files.file:
        if _file.name not in _seen:
            _pool.Add(_file)
            _seen.add(_file.name)


def proto(name: str) -> type[Any]:
    """Return the class of a message, for example cosmos.tx.v1beta1.TxRaw."""
    return message_factory.GetMessageClass(_pool.FindMessageTypeByName(name))


def pack(name: str, **fields: Any) -> any_pb2.Any:
    value: Message = proto(name)(**fields)
    return any_pb2.Any(type_url="/" + name, value=value.SerializeToString())


def _coin(amount: int) -> dict[str, str]:
    return {"denom": DENOM, "amount": str(amount)}


def send(sender: str, receiver: str, amount: int) -> any_pb2.Any:
    return pack("cosmos.bank.v1beta1.MsgSend", from_address=sender, to_address=receiver, amount=[_coin(amount)])


def delegate(sender: str, validator: str, amount: int) -> any_pb2.Any:
    return pack(
        "cosmos.staking.v1beta1.MsgDelegate",
        delegator_address=sender,
        validator_address=validator,
        amount=_coin(amount),
    )


def undelegate(sender: str, validator: str, amount: int) -> any_pb2.Any:
    return pack(
        "cosmos.staking.v1beta1.MsgUndelegate",
        delegator_address=sender,
        validator_address=validator,
        amount=_coin(amount),
    )


def redelegate(sender: str, source: str, target: str, amount: int) -> any_pb2.Any:
    return pack(
        "cosmos.staking.v1beta1.MsgBeginRedelegate",
        delegator_address=sender, validator_src_address=source, validator_dst_address=target, amount=_coin(amount),
    )  # fmt: skip


def withdraw_rewards(sender: str, validator: str) -> any_pb2.Any:
    return pack(
        "cosmos.distribution.v1beta1.MsgWithdrawDelegatorReward", delegator_address=sender, validator_address=validator
    )


def vote(sender: str, proposal_id: int, option: str) -> any_pb2.Any:
    """option is yes, no, abstain or no_with_veto."""
    return pack("cosmos.gov.v1.MsgVote", voter=sender, proposal_id=proposal_id, option=f"VOTE_OPTION_{option.upper()}")


def create_did(controller: str, salt: bytes, methods: list[dict[str, Any]], recovery: str = "") -> any_pb2.Any:
    """A method is {"id": "key-1", "type": "KEY_TYPE_ED25519", "public_key": bytes, "assertion": True}."""
    return pack("wanger.identity.v1.MsgCreateDid", controller=controller, salt=salt, recovery=recovery, methods=methods)


def did_for(controller: str, salt: bytes) -> str:
    """Return the identifier that create_did will give for this controller and salt."""
    address = address_bytes(controller)
    digest = hashlib.sha256(b"wanger/did/v1" + bytes([len(address)]) + address + salt).digest()
    return "did:wanger:" + digest[:20].hex()


def transfer_asset(owner: str, collection_id: str, asset_id: str, receiver: str) -> any_pb2.Any:
    return pack(
        "wanger.assets.v1.MsgTransferAsset", owner=owner, collection_id=collection_id, id=asset_id, receiver=receiver
    )
