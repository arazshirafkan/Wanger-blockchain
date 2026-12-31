"""Python SDK of the Wanger network. It talks to the REST port of a node, or to a gateway. Test networks only."""

from . import messages as msg
from .client import Client, Network, SignedTx, TxResult
from .errors import ErrorCode, WangerError, classify
from .key import Key, is_address, new_mnemonic
from .messages import DENOM, did_for

__version__ = "0.1.0"
__all__ = [
    "DENOM", "Client", "ErrorCode", "Key", "Network", "SignedTx", "TxResult", "WangerError",
    "classify", "did_for", "is_address", "msg", "new_mnemonic",
]  # fmt: skip
