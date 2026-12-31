import { readFileSync } from "node:fs";
import { randomBytes } from "node:crypto";
import { beforeAll, describe, expect, test } from "vitest";
import { issueCredential, newCredentialKey, presentCredential, revocationCommitment, verifyPresentation } from "../src/credentials.js";
import { Client, decodeTx, didFor, Key, KeyType, msg, newMnemonic, TransferPolicy, WangerError, type SignOptions } from "../src/index.js";

const env = process.env;
const code = (promise: Promise<unknown>) =>
  promise.then(() => "ok", (e) => { if (e instanceof WangerError) return e.code; throw e; });

describe.skipIf(!env["WANGER_REST"])("on a network", { timeout: 60_000 }, () => {
  const key = (name: string) => Key.fromMnemonic(readFileSync(`${env["WANGER_HOME"]}/${name}.mnemonic`, "utf8"));
  const network = { chainId: env["WANGER_CHAIN_ID"]!, endpoint: env["WANGER_REST"]! };
  let client: Client, alice: Key, bob: Key;
  beforeAll(async () => { client = await Client.connect(network); alice = key("alice"); bob = key("bob"); });

  test("a transfer is followed into its block and paid once", async () => {
    const before = await client.balance(bob.address);
    const tx = await client.sign(alice, [msg.send(alice.address, bob.address, 1000n)], { memo: "sdk" });
    const shown = decodeTx(tx.bytes);
    expect(shown).toMatchObject({ memo: "sdk", fee: tx.fee, sequence: tx.sequence, timeoutHeight: tx.timeoutHeight });
    expect(shown.messages).toMatchObject([{ type: "cosmos.bank.v1beta1.MsgSend", value: { toAddress: bob.address, amount: [{ amount: "1000" }] } }]);
    expect(await client.lookup(tx.hash)).toBeUndefined();
    for (let i = 0; i < 3; i++) await client.submit(tx);
    const result = await client.wait(tx);
    expect(result.hash).toBe(tx.hash);
    expect(await client.balance(bob.address)).toBe(before + 1000n);
  });

  test("errors", async () => {
    const send = (amount: bigint, o: SignOptions = {}) => code(client.send(alice, [msg.send(alice.address, bob.address, amount)], o));
    expect(await send(10n ** 18n)).toBe("insufficient_funds");
    expect(await send(1n, { gasLimit: 200_000n, fee: 1n })).toBe("insufficient_fee");
    expect(await send(1n, { fee: 2_000_000n })).toBe("fee_too_high");
    expect(await send(10n ** 18n, { gasLimit: 200_000n })).toBe("failed");
    const poor = Key.fromMnemonic(newMnemonic());
    expect(await code(client.send(poor, [msg.send(poor.address, bob.address, 1n)]))).toBe("insufficient_funds");
    expect(await code(Client.connect({ ...network, chainId: "wanger-local-1" }))).toBe("wrong_chain");
    expect(await code(Client.connect({ ...network, endpoint: "http://127.0.0.1:1" }))).toBe("unavailable");

    const pay = () => client.sign(alice, [msg.send(alice.address, bob.address, 1n)], { lifetime: 8n, memo: Math.random().toString() });
    const [first, second] = await Promise.all([pay(), pay()]);
    await client.submit(first);
    await client.wait(first);
    expect(await code(client.submit(second))).toBe("sequence_mismatch");
    expect(await code(client.wait(second))).toBe("replaced");
    const late = await client.sign(alice, [msg.send(alice.address, bob.address, 1n)], { lifetime: 1n });
    await new Promise((r) => setTimeout(r, 3000));
    expect(await code(client.wait(late))).toBe("expired");
    expect(await code(client.wait(await pay(), { signal: AbortSignal.timeout(50) }))).toBe("uncertain");
  });

  test("staking, assets", async () => {
    const { validators } = await client.query("/cosmos/staking/v1beta1/validators");
    const validator = validators[0].operator_address;
    await client.send(alice, [msg.delegate(alice.address, validator, 5_000_000n)]);
    await client.send(alice, [msg.withdrawRewards(alice.address, validator), msg.undelegate(alice.address, validator, 1_000_000n)]);
    const id = "c" + randomBytes(6).toString("hex"), sha256 = randomBytes(32);
    await client.send(alice, [
      msg.createCollection({ issuer: alice.address, id, policy: TransferPolicy.OPEN, metadata: { uri: "https://example.com/c.json", sha256 } }),
      msg.registerAsset({ issuer: alice.address, collectionId: id, id: "one", owner: bob.address, metadata: { uri: "https://example.com/1.json", sha256 } }),
    ]);
    await client.send(bob, [msg.transferAsset(bob.address, id, "one", alice.address)]);
    const { asset } = await client.query(`/wanger/assets/v1/collections/${id}/assets/one`);
    expect(asset.owner).toBe(alice.address);
  });

  test("a credential is issued, shown in part, and revoked", async () => {
    const issuer = newCredentialKey(), holder = newCredentialKey(), salt = randomBytes(32), did = didFor(alice.address, salt);
    await client.send(alice, [msg.createDid({
      controller: alice.address, salt,
      methods: [{ id: "key-1", type: KeyType.ED25519, publicKey: issuer.publicKey, assertion: true }],
    })]);
    const { credential, revocationId } = await issueCredential({
      issuer: { did, keyId: "key-1", secret: issuer.secret }, holder: holder.publicKey, type: "https://example.com/member",
      claims: { name: "Test Person", level: "gold" }, expiresAt: new Date(Date.now() + 3_600_000),
    });
    const to = { audience: "https://shop.example", nonce: "n1" };
    const expected = { ...to, type: "https://example.com/member", issuers: [did] };
    const shown = await presentCredential(credential, ["level"], to, holder.secret);
    expect((await verifyPresentation(client, shown, expected)).claims).toEqual({ level: "gold" });
    expect(Buffer.from(shown, "base64url").toString("latin1") + shown).not.toContain("Test Person");

    const refuse = (p: string, e = expected) => expect(verifyPresentation(client, p, e)).rejects.toThrow();
    await refuse(shown, { ...expected, nonce: "n2" }); // replay
    await refuse(shown, { ...expected, audience: "https://other.example" });
    await refuse(shown, { ...expected, issuers: [] });
    await refuse(credential); // no proof of possession
    await refuse(await presentCredential(credential, ["level"], to, newCredentialKey().secret)); // stolen
    const forged = await issueCredential({
      issuer: { did, keyId: "key-1", secret: newCredentialKey().secret }, holder: holder.publicKey, type: expected.type,
      claims: { level: "gold" }, expiresAt: new Date(Date.now() + 3_600_000),
    });
    await refuse(await presentCredential(forged.credential, ["level"], to, holder.secret));

    await client.send(alice, [msg.revokeCredential(alice.address, did, revocationCommitment(revocationId))]);
    await expect(verifyPresentation(client, shown, expected)).rejects.toThrow("revoked");
  });
});
