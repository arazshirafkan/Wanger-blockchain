import { create, createRegistry, fromBinary, type DescMessage, type Message, type MessageInitShape } from "@bufbuild/protobuf";
import { anyPack, anyUnpack, type Any } from "@bufbuild/protobuf/wkt";
import { sha256 } from "@noble/hashes/sha2.js";
import { bytesToHex, concatBytes, utf8ToBytes } from "@noble/hashes/utils.js";
import { MsgSendSchema } from "./gen/cosmos/bank/v1beta1/tx_pb.js";
import { MsgWithdrawDelegatorRewardSchema } from "./gen/cosmos/distribution/v1beta1/tx_pb.js";
import { VoteOption } from "./gen/cosmos/gov/v1/gov_pb.js";
import { MsgVoteSchema } from "./gen/cosmos/gov/v1/tx_pb.js";
import { MsgBeginRedelegateSchema, MsgDelegateSchema, MsgUndelegateSchema } from "./gen/cosmos/staking/v1beta1/tx_pb.js";
import { AuthInfoSchema, TxBodySchema, TxRawSchema } from "./gen/cosmos/tx/v1beta1/tx_pb.js";
import * as assets from "./gen/wanger/assets/v1/assets_pb.js";
import * as identity from "./gen/wanger/identity/v1/identity_pb.js";
import { addressBytes } from "./key.js";

export { VoteOption };
export { TransferPolicy } from "./gen/wanger/assets/v1/assets_pb.js";
export { KeyType } from "./gen/wanger/identity/v1/identity_pb.js";

export const DENOM = "uwang";

const coin = (amount: bigint) => ({ denom: DENOM, amount: amount.toString() });
const pack = <D extends DescMessage>(schema: D, init: MessageInitShape<D>): Any => {
  const any = anyPack(schema, create(schema, init));
  any.typeUrl = "/" + schema.typeName; // the chain expects no host name in front
  return any;
};

/** Messages of the chain. Amounts are in uwang; 1 WANG is 1,000,000 uwang. */
export const msg = {
  send: (from: string, to: string, amount: bigint) => pack(MsgSendSchema, { fromAddress: from, toAddress: to, amount: [coin(amount)] }),
  delegate: (from: string, validator: string, amount: bigint) =>
    pack(MsgDelegateSchema, { delegatorAddress: from, validatorAddress: validator, amount: coin(amount) }),
  undelegate: (from: string, validator: string, amount: bigint) =>
    pack(MsgUndelegateSchema, { delegatorAddress: from, validatorAddress: validator, amount: coin(amount) }),
  redelegate: (from: string, source: string, target: string, amount: bigint) =>
    pack(MsgBeginRedelegateSchema, { delegatorAddress: from, validatorSrcAddress: source, validatorDstAddress: target, amount: coin(amount) }),
  withdrawRewards: (from: string, validator: string) =>
    pack(MsgWithdrawDelegatorRewardSchema, { delegatorAddress: from, validatorAddress: validator }),
  vote: (from: string, proposalId: bigint, option: VoteOption) => pack(MsgVoteSchema, { voter: from, proposalId, option }),

  createDid: (init: MessageInitShape<typeof identity.MsgCreateDidSchema>) => pack(identity.MsgCreateDidSchema, init),
  updateDid: (init: MessageInitShape<typeof identity.MsgUpdateDidSchema>) => pack(identity.MsgUpdateDidSchema, init),
  deactivateDid: (signer: string, id: string) => pack(identity.MsgDeactivateDidSchema, { signer, id }),
  revokeCredential: (signer: string, issuer: string, commitment: Uint8Array) =>
    pack(identity.MsgRevokeCredentialSchema, { signer, issuer, commitment }),

  createCollection: (init: MessageInitShape<typeof assets.MsgCreateCollectionSchema>) => pack(assets.MsgCreateCollectionSchema, init),
  updateCollection: (init: MessageInitShape<typeof assets.MsgUpdateCollectionSchema>) => pack(assets.MsgUpdateCollectionSchema, init),
  registerAsset: (init: MessageInitShape<typeof assets.MsgRegisterAssetSchema>) => pack(assets.MsgRegisterAssetSchema, init),
  approveTransfer: (issuer: string, collectionId: string, id: string, receiver: string) =>
    pack(assets.MsgApproveTransferSchema, { issuer, collectionId, id, receiver }),
  transferAsset: (owner: string, collectionId: string, id: string, receiver: string) =>
    pack(assets.MsgTransferAssetSchema, { owner, collectionId, id, receiver }),
  setFrozen: (issuer: string, collectionId: string, id: string, frozen: boolean) =>
    pack(assets.MsgSetFrozenSchema, { issuer, collectionId, id, frozen }),
  retireAsset: (owner: string, collectionId: string, id: string) => pack(assets.MsgRetireAssetSchema, { owner, collectionId, id }),
};

/** The identifier that createDid will give for this controller and salt. */
export function didFor(controller: string, salt: Uint8Array): string {
  const address = addressBytes(controller);
  const hash = sha256(concatBytes(utf8ToBytes("wanger/did/v1"), Uint8Array.of(address.length), address, salt));
  return "did:wanger:" + bytesToHex(hash.subarray(0, 20));
}

const known = createRegistry(
  MsgSendSchema, MsgDelegateSchema, MsgUndelegateSchema, MsgBeginRedelegateSchema, MsgWithdrawDelegatorRewardSchema, MsgVoteSchema,
  identity.MsgCreateDidSchema, identity.MsgUpdateDidSchema, identity.MsgDeactivateDidSchema, identity.MsgRevokeCredentialSchema,
  assets.MsgCreateCollectionSchema, assets.MsgUpdateCollectionSchema, assets.MsgRegisterAssetSchema, assets.MsgApproveTransferSchema,
  assets.MsgTransferAssetSchema, assets.MsgSetFrozenSchema, assets.MsgRetireAssetSchema,
);

export interface Decoded {
  messages: { type: string; value: Message | undefined }[];
  memo: string;
  timeoutHeight: bigint;
  sequence: bigint;
  fee: bigint;
  gasLimit: bigint;
  granter: string;
}

/**
 * Reads a transaction from its bytes, so that a wallet shows what will really be signed and not what a page claims.
 * A message whose value is undefined is unknown: a wallet must not sign it.
 */
export function decodeTx(bytes: Uint8Array): Decoded {
  const raw = fromBinary(TxRawSchema, bytes);
  const body = fromBinary(TxBodySchema, raw.bodyBytes);
  const auth = fromBinary(AuthInfoSchema, raw.authInfoBytes);
  const foreign = auth.fee?.amount.find((c) => c.denom !== DENOM);
  if (foreign) throw new Error(`the fee is in another token: ${foreign.denom}`);
  return {
    messages: body.messages.map((any) => ({ type: any.typeUrl.replace(/^\//, ""), value: anyUnpack(any, known) })),
    memo: body.memo,
    timeoutHeight: body.timeoutHeight,
    sequence: auth.signerInfos[0]?.sequence ?? 0n,
    fee: auth.fee?.amount.reduce((sum, c) => sum + BigInt(c.amount), 0n) ?? 0n,
    gasLimit: auth.fee?.gasLimit ?? 0n,
    granter: auth.fee?.granter ?? "",
  };
}

