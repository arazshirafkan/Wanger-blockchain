import base64
import contextlib
import hashlib
import json
import time
import urllib.error
import urllib.parse
import urllib.request
from collections.abc import Sequence
from dataclasses import dataclass
from decimal import ROUND_CEILING, Decimal
from typing import Any

from google.protobuf import any_pb2

from .errors import ErrorCode, WangerError, classify
from .key import Key
from .messages import DENOM, pack, proto


@dataclass(frozen=True)
class Network:
    chain_id: str
    endpoint: str
    """REST address of a node, or of a gateway with /node at the end, for example http://127.0.0.1:1317."""


@dataclass(frozen=True)
class SignedTx:
    """Ready to be sent, now or later. Store it before sending it if the program may stop."""

    raw: bytes
    hash: str
    sender: str
    sequence: int
    timeout_height: int
    signed_height: int
    """The chain was here when it was signed: no earlier block can have it."""
    fee: int
    gas_limit: int


@dataclass(frozen=True)
class TxResult:
    hash: str
    height: int
    gas_used: int
    events: list[dict[str, Any]]


INDEX_LAG = 2
"""How far a node must be ahead of a block before "not found" means that the block does not have a transaction.

A node indexes a block while it already works on the next one.
"""


def _charged(events: list[dict[str, Any]]) -> bool:
    """Whether a transaction used its sequence and paid its fee.

    A block can also have one that was refused before that, for example because the one before it was lost. That one did
    nothing, and a later block can still execute the same bytes.
    """
    return any(e["type"] == "tx" and any(a["key"] == "acc_seq" for a in e["attributes"]) for e in events)


def tx_hash(raw: bytes) -> str:
    return hashlib.sha256(raw).hexdigest().upper()


class Client:
    """Transactions of one account must be sent one after the other."""

    def __init__(self, network: Network, timeout: float = 10) -> None:
        if urllib.parse.urlsplit(network.endpoint).scheme not in ("http", "https"):
            raise ValueError("the endpoint must start with http:// or https://")
        self.chain_id = network.chain_id
        self._endpoint = network.endpoint.rstrip("/")
        self._timeout = timeout

    @classmethod
    def connect(cls, network: Network, timeout: float = 10) -> "Client":
        """Connect and check that the node belongs to the chain."""
        client = cls(network, timeout)
        found = client.query("/cosmos/base/tendermint/v1beta1/blocks/latest")["sdk_block"]["header"]["chain_id"]
        if found != network.chain_id:
            raise WangerError(ErrorCode.WRONG_CHAIN, f"the node belongs to {found}, not to {network.chain_id}")
        return client

    def _http(self, path: str, body: dict[str, Any] | None = None) -> tuple[int, dict[str, Any]]:
        status, answer, _ = self._http_at(path, body)
        return status, answer

    def _http_at(self, path: str, body: dict[str, Any] | None = None) -> tuple[int, dict[str, Any], int]:
        """Return also the height of the node when it answered, 0 if the answer does not say."""
        data = None if body is None else json.dumps(body).encode()
        request = urllib.request.Request(self._endpoint + path, data, {"content-type": "application/json"})  # noqa: S310
        try:
            try:
                with urllib.request.urlopen(request, timeout=self._timeout) as answer:  # noqa: S310
                    status, text, headers = answer.status, answer.read(), answer.headers
            except urllib.error.HTTPError as error:
                status, text, headers = error.code, error.read(), error.headers
            name = "x-cosmos-block-height"
            height = headers.get(name) or headers.get("grpc-metadata-" + name) or ""
            return status, json.loads(text), int(height) if height.isdecimal() else 0
        except (OSError, ValueError) as error:
            raise WangerError(ErrorCode.UNAVAILABLE, f"no usable answer from the node: {error}") from error

    def query(self, path: str) -> dict[str, Any]:
        """Any query of the REST interface. Numbers of 64 bits arrive as strings."""
        status, body = self._http(path)
        if status != 200:
            raise WangerError(ErrorCode.UNAVAILABLE, f"{status}: {body.get('message')}")
        return body

    def height(self) -> int:
        return int(self.query("/cosmos/base/tendermint/v1beta1/blocks/latest")["sdk_block"]["header"]["height"])

    def balance(self, address: str) -> int:
        """Return the free balance in uwang."""
        path = f"/cosmos/bank/v1beta1/balances/{urllib.parse.quote(address)}/by_denom?denom={DENOM}"
        return int(self.query(path)["balance"]["amount"])

    def account(self, address: str) -> tuple[int, int]:
        """Return number and sequence."""
        return self._account_at(address)[:2]

    def _account_at(self, address: str) -> tuple[int, int, int]:
        status, body, height = self._http_at(f"/cosmos/auth/v1beta1/account_info/{urllib.parse.quote(address)}")
        if status == 404:
            raise WangerError(ErrorCode.INSUFFICIENT_FUNDS, "the account does not exist yet: send tokens to it first")
        if status != 200:
            raise WangerError(ErrorCode.UNAVAILABLE, f"{status}: {body.get('message')}")
        return int(body["info"].get("account_number", 0)), int(body["info"].get("sequence", 0)), height

    def fee_for(self, gas_limit: int) -> int:
        """Return the fee for a gas limit at the floor of the chain, rounded up."""
        price = Decimal(self.query("/wanger/fees/v1/params")["params"]["min_gas_price"]["amount"])
        return int((price * gas_limit).to_integral_value(ROUND_CEILING))

    def sign(
        self,
        key: Key,
        messages: Sequence[any_pb2.Any],
        *,
        memo: str = "",
        gas_limit: int | None = None,
        fee: int | None = None,
        max_fee: int = 1_000_000,
        lifetime: int = 60,
        granter: str = "",
    ) -> SignedTx:
        """Build and sign a transaction but do not send it.

        Without gas_limit the node simulates it, and 30% and 20,000 are added. Without fee it is the floor of the chain.
        lifetime is in blocks. The memo is public for ever.
        """
        number, sequence = self.account(key.address)
        signed_height = self.height()
        timeout_height = signed_height + lifetime
        anys = [{"type_url": m.type_url, "value": m.value} for m in messages]  # our pool has its own Any
        body = proto("cosmos.tx.v1beta1.TxBody")(
            messages=anys, memo=memo, timeout_height=timeout_height
        ).SerializeToString()
        packed = pack("cosmos.crypto.secp256k1.PubKey", key=key.public_key)
        public_key = {"type_url": packed.type_url, "value": packed.value}

        def auth_info(gas: int, amount: int) -> bytes:
            signer = {
                "public_key": public_key,
                "sequence": sequence,
                "mode_info": {"single": {"mode": "SIGN_MODE_DIRECT"}},
            }
            coins = [{"denom": DENOM, "amount": str(amount)}] if amount else []
            fee_part = {"amount": coins, "gas_limit": gas, "granter": granter}
            raw: bytes = proto("cosmos.tx.v1beta1.AuthInfo")(signer_infos=[signer], fee=fee_part).SerializeToString()
            return raw

        def encode(auth: bytes, signature: bytes) -> bytes:
            raw: bytes = proto("cosmos.tx.v1beta1.TxRaw")(
                body_bytes=body, auth_info_bytes=auth, signatures=[signature]
            ).SerializeToString()
            return raw

        if gas_limit is None:
            used = self._simulate(encode(auth_info(0, 0), b""))
            gas_limit = used * 13 // 10 + 20_000
        if fee is None:
            fee = self.fee_for(gas_limit)
        if fee > max_fee:
            raise WangerError(ErrorCode.FEE_TOO_HIGH, f"the fee of {fee} uwang is above the limit of {max_fee}")
        auth = auth_info(gas_limit, fee)
        doc = proto("cosmos.tx.v1beta1.SignDoc")(
            body_bytes=body, auth_info_bytes=auth, chain_id=self.chain_id, account_number=number
        ).SerializeToString()
        raw = encode(auth, key.sign(doc))
        return SignedTx(raw, tx_hash(raw), key.address, sequence, timeout_height, signed_height, fee, gas_limit)

    def _simulate(self, raw: bytes) -> int:
        status, body = self._http("/cosmos/tx/v1beta1/simulate", {"tx_bytes": base64.b64encode(raw).decode()})
        if status == 200:
            return int(body["gas_info"]["gas_used"])
        text = str(body.get("message"))
        if "insufficient funds" in text:
            raise WangerError(ErrorCode.INSUFFICIENT_FUNDS, text)
        raise WangerError(ErrorCode.UNAVAILABLE if status in (429, 502, 503) else ErrorCode.INVALID_TRANSACTION, text)

    def submit(self, tx: SignedTx) -> None:
        """Send the transaction once. No exception means that a node accepted it, not that it is in a block."""
        request = {"tx_bytes": base64.b64encode(tx.raw).decode(), "mode": "BROADCAST_MODE_SYNC"}
        status, body = self._http("/cosmos/tx/v1beta1/txs", request)
        res = body.get("tx_response")
        if status != 200 or not res:
            text = str(body.get("message"))
            full = "mempool is full" in text
            raise WangerError(ErrorCode.MEMPOOL_FULL if full else ErrorCode.UNAVAILABLE, text, tx.hash)
        if res["code"] == 0 or (res["codespace"] == "sdk" and res["code"] == 19):
            return
        raise WangerError(classify(res["codespace"], res["code"]), res["raw_log"], tx.hash)

    def lookup(self, hash_: str) -> TxResult | None:
        """Return the result, or None if the node knows no block with it. Raise "failed" if its message failed."""
        return self._lookup_at(hash_)[0]

    def _lookup_at(self, hash_: str) -> tuple[TxResult | None, int]:
        status, body, height = self._http_at(f"/cosmos/tx/v1beta1/txs/{urllib.parse.quote(hash_)}")
        if status == 404:
            return None, height
        if status != 200:
            raise WangerError(ErrorCode.UNAVAILABLE, f"{status}: {body.get('message')}")
        res = body["tx_response"]
        if res["code"] != 0:
            if not _charged(res.get("events") or []):
                return None, height
            raise WangerError(ErrorCode.FAILED, res["raw_log"], res["txhash"])
        return TxResult(res["txhash"], int(res["height"]), int(res["gas_used"]), res["events"]), height

    def wait(self, tx: SignedTx, timeout: float = 180) -> TxResult:
        """Follow a submitted transaction to its end; send the same bytes again while it is in no block.

        After timeout seconds it raises "uncertain": the transaction can still be committed until its timeout height.

        "expired" and "replaced" allow the caller to pay again, so they need proof: the node that does not find the
        transaction must have all blocks since it was signed and be past every block that could have it.
        """
        # Each round is one small question. When a network is overloaded, thousands wait at once, and they must not
        # make it worse.
        end, pause, poll = time.monotonic() + timeout, 2.0, 0.5
        next_ = time.monotonic() + pause  # look at the account and send again
        used_at = 0  # the node had the sequence in use at this height
        while time.monotonic() < end:
            try:
                result, height = self._lookup_at(tx.hash)
                if not result and not height:
                    # The node does not say its height: ask, and look once more, because it may have a new block now.
                    height = self.height()
                    result = self._lookup_at(tx.hash)[0]
                if result:
                    return result
                verdict = None
                if used_at and height >= used_at + INDEX_LAG:
                    verdict = WangerError(ErrorCode.REPLACED, "another transaction used its sequence", tx.hash)
                elif tx.timeout_height and height >= tx.timeout_height + INDEX_LAG:
                    verdict = WangerError(ErrorCode.EXPIRED, f"in no block up to height {tx.timeout_height}", tx.hash)
                if verdict:
                    # A node that began with a snapshot does not know older blocks. Then this raises "unavailable".
                    self.query(f"/cosmos/base/tendermint/v1beta1/blocks/{max(tx.signed_height, 1)}")
                    raise verdict
                if not used_at and time.monotonic() > next_:
                    _, sequence, seen_at = self._account_at(tx.sender)
                    if sequence > tx.sequence:
                        used_at = max(seen_at, height)
                    else:
                        pause = min(2 * pause, 60)
                        next_ = time.monotonic() + pause
                        if not tx.timeout_height or height < tx.timeout_height:
                            with contextlib.suppress(WangerError):  # the block decides, not this answer
                                self.submit(tx)
            except WangerError as error:
                if error.code != ErrorCode.UNAVAILABLE:
                    raise
            time.sleep(min(poll, max(0.0, end - time.monotonic())))
            poll = min(poll * 1.25, 5.0)
        raise WangerError(ErrorCode.UNCERTAIN, f"it can still be committed until height {tx.timeout_height}", tx.hash)

    def send(self, key: Key, messages: Sequence[any_pb2.Any], timeout: float = 180, **options: Any) -> TxResult:
        """Sign, submit and wait. After "uncertain" call wait or lookup with the hash; do not send again."""
        tx = self.sign(key, messages, **options)
        try:
            self.submit(tx)
        except WangerError as error:
            if error.code not in (ErrorCode.MEMPOOL_FULL, ErrorCode.UNAVAILABLE):
                raise
        return self.wait(tx, timeout)
