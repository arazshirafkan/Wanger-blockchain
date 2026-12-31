# @wanger/sdk (TypeScript)

For test networks, in browsers and in Node.js 22 or newer. Not published. In this repository it is an npm workspace.

```ts
import { Client, Key, LOCAL, msg } from "@wanger/sdk";

const client = await Client.connect(LOCAL);
const key = Key.fromMnemonic(words);
const result = await client.send(key, [msg.send(key.address, receiver, 1_000_000n)]); // 1 WANG
console.log(result.hash, result.height);
```

`send` returns when the transaction is in a block. Read [the guide](../../docs/developers/SDK_GUIDES.md) about the error `uncertain`
before you move anything that matters. `@wanger/sdk/credentials` holds credentials that never touch the chain.
