# wanger-sdk (Python)

For test networks. Not published. Install from the repository: `pip install ./sdk/python`.

```python
from wanger_sdk import Client, Key, Network, msg

client = Client.connect(Network("wanger-local-1", "http://127.0.0.1:1317"))
key = Key.from_mnemonic(words)
result = client.send(key, [msg.send(key.address, receiver, 1_000_000)])  # 1 WANG
print(result.hash, result.height)
```

`send` returns when the transaction is in a block. Read [the guide](../../docs/developers/SDK_GUIDES.md) about the error `uncertain`
before you move anything that matters.
