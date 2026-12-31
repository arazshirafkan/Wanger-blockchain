"""What wait says when the node is slow, new, or has lost the transaction. The node is a small program in here."""

import json
import threading
from collections.abc import Iterator
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

import pytest

from wanger_sdk import Client, Network, WangerError
from wanger_sdk.client import SignedTx, tx_hash

TX = SignedTx(b"bytes", tx_hash(b"bytes"), "wanger1sender", 7, 20, 10, 1, 1)


class Node:
    """A height that grows by one with each question for the transaction."""

    def __init__(self) -> None:
        self.height, self.first_block = 10, 1
        self.sequence_from = 10**9  # height at which the sequence is in use
        self.committed_at = 10**9
        self.refused_at = 10**9  # a block had it too early
        self.index_after = 0  # questions for the transaction that find nothing although it is in a block
        self.grows_until = 10**9
        self.submitted: list[str] = []
        self.answers_height = True

    def answer(self, path: str, body: dict[str, str] | None) -> tuple[int, dict[str, object]]:
        if body is not None:
            self.submitted.append(body["tx_bytes"])
            return 200, {"tx_response": {"code": 0, "codespace": "", "raw_log": ""}}
        if path.endswith("/blocks/latest"):
            return 200, {"sdk_block": {"header": {"height": str(self.height), "chain_id": "c"}}}
        if "/blocks/" in path:
            known = int(path.rsplit("/", 1)[1]) >= self.first_block
            return (200, {}) if known else (400, {"message": "height is not available"})
        if "/account_info/" in path:
            return 200, {"info": {"account_number": "1", "sequence": "8" if self.height >= self.sequence_from else "7"}}
        self.height = min(self.height + 1, self.grows_until)
        if self.refused_at <= self.height < self.committed_at:  # without events: it did not use its sequence
            refusal = {"code": 32, "txhash": TX.hash, "height": "11", "raw_log": "sequence", "events": []}
            return 200, {"tx_response": refusal}
        if self.height >= self.committed_at:
            self.index_after -= 1
            if self.index_after < 0:
                height = str(self.committed_at)
                return 200, {
                    "tx_response": {"code": 0, "txhash": TX.hash, "height": height, "gas_used": "1", "events": []}
                }
        return 404, {"message": "not found"}


@pytest.fixture
def node() -> Iterator[tuple[Node, Client]]:
    fake = Node()

    class Handler(BaseHTTPRequestHandler):
        def do(self) -> None:
            size = int(self.headers.get("content-length") or 0)
            status, answer = fake.answer(self.path, json.loads(self.rfile.read(size)) if size else None)
            data = json.dumps(answer).encode()
            self.send_response(status)
            if fake.answers_height:
                self.send_header(
                    "x-cosmos-block-height" if status == 200 else "Grpc-Metadata-X-Cosmos-Block-Height",
                    str(fake.height),
                )
            self.send_header("content-length", str(len(data)))
            self.end_headers()
            self.wfile.write(data)

        do_GET = do_POST = do  # noqa: N815

        def log_message(self, *_: object) -> None: ...

    server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
    threading.Thread(target=server.serve_forever, daemon=True).start()
    yield fake, Client(Network("c", f"http://127.0.0.1:{server.server_port}"))
    server.shutdown()


def verdict(client: Client, timeout: float = 30) -> str:
    try:
        client.wait(TX, timeout)
    except WangerError as error:
        return error.code
    return "committed"


@pytest.mark.parametrize("answers_height", [True, False])
def test_a_slow_index_is_not_the_end(node: tuple[Node, Client], answers_height: bool) -> None:
    fake, client = node
    fake.answers_height = answers_height
    # The transaction itself used the sequence, but the node takes long to write its index and stays at this block.
    fake.committed_at = fake.sequence_from = fake.grows_until = 13
    fake.index_after = 6
    assert verdict(client) == "committed"


def test_another_transaction_used_the_sequence(node: tuple[Node, Client]) -> None:
    fake, client = node
    fake.sequence_from = 12
    assert verdict(client) == "replaced"
    assert fake.height >= 14


def test_the_timeout_height_is_past(node: tuple[Node, Client]) -> None:
    fake, client = node
    fake.height = 17
    assert verdict(client) == "expired"
    assert fake.height >= 22


@pytest.mark.parametrize(("committed_at", "end"), [(14, "committed"), (10**9, "replaced")])
def test_a_block_that_refuses_it_is_not_the_end(node: tuple[Node, Client], committed_at: int, end: str) -> None:
    fake, client = node
    fake.refused_at, fake.committed_at, fake.sequence_from = 11, committed_at, 14
    assert verdict(client) == end


@pytest.mark.parametrize("sequence_from", [12, 10**9])
def test_a_node_without_the_old_blocks_proves_nothing(node: tuple[Node, Client], sequence_from: int) -> None:
    fake, client = node
    fake.height, fake.first_block, fake.sequence_from = 18, 15, sequence_from
    assert verdict(client, 4) == "uncertain"


def test_the_same_bytes_are_sent_again(node: tuple[Node, Client]) -> None:
    fake, client = node
    fake.grows_until = 15
    assert verdict(client, 8) == "uncertain"
    assert fake.submitted == ["Ynl0ZXM="] * 2  # after about 2 s and 4 s more, then only after another 8 s
