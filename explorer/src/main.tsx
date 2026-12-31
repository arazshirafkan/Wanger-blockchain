import { StrictMode, useState, type FormEvent } from "react";
import { createRoot } from "react-dom/client";
import {
  Amount, api, ApiError, Facts, formatNumber, formatPercent, formatTime, Id, Load, LocaleProvider, MessageNames, Pager, Shell, StateBadge, Table, useApi, useLocale, useMessageName, useRoute,
  type Account, type Block, type NetworkInfo, type Proposal, type Tx, type Validator,
} from "@wanger/web";
import "@wanger/web/style.css";
import { texts } from "./texts.ts";

const API = "/api/v1";
const link = { tx: (h: string) => `#/tx/${h}`, block: (h: string) => `#/block/${h}`, account: (a: string) => `#/account/${a}`, validator: (a: string) => `#/validator/${a}` };

function Height({ value }: { value: string }) {
  const { lang } = useLocale();
  return <a href={link.block(value)}>{formatNumber(value, lang)}</a>;
}

function TxTable({ list }: { list: Tx[] }) {
  const { t, lang } = useLocale();
  return (
    <Table caption={t("transactions")} head={[t("hash"), t("kind"), t("state"), t("block"), t("time")]} rows={list.map((x) => ({
      key: x.hash,
      cells: [
        <Id value={x.hash} href={link.tx(x.hash)} />, <MessageNames messages={x.transaction?.messages ?? []} />, <StateBadge state={x.state} />,
        x.transaction && <Height value={x.transaction.height} />, x.transaction && formatTime(x.transaction.time, lang),
      ],
    }))} />
  );
}

function BlockTable({ list }: { list: Block[] }) {
  const { t, lang } = useLocale();
  return (
    <Table caption={t("blocks")} head={[t("height"), t("time"), t("transactions"), t("proposer")]} rows={list.map((b) => ({
      key: b.height, cells: [<Height value={b.height} />, formatTime(b.time, lang), formatNumber(b.tx_count, lang), <Id value={b.proposer} />],
    }))} />
  );
}

function Search() {
  const { t } = useLocale();
  const [text, setText] = useState(""), [error, setError] = useState("");
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setError("");
    try {
      const { kind, id } = await api<{ kind: string; id: string }>(`${API}/search?q=${encodeURIComponent(text.trim())}`);
      location.hash = `/${kind === "transaction" ? "tx" : kind}/${id}`;
      setText("");
    } catch (x) {
      setError(t(x instanceof ApiError && x.status === 404 ? "notFound" : "error"));
    }
  };
  return (
    <form className="search" role="search" onSubmit={submit}>
      <input dir="auto" type="search" required aria-label={t("search")} placeholder={t("searchHint")} value={text} onChange={(e) => setText(e.target.value)} />
      <button>{t("search")}</button>
      {error && <p role="alert">{error}</p>}
    </form>
  );
}

function Home() {
  const { t, lang } = useLocale();
  const network = useApi<NetworkInfo>(`${API}/network`, 3000), blocks = useApi<{ blocks: Block[] }>(`${API}/blocks?limit=8`, 3000), txs = useApi<{ transactions: Tx[] }>(`${API}/transactions?limit=8`, 3000);
  return (
    <>
      <h1>{t("overview")}</h1>
      <Load from={network}>{(n) => (
        <div className="grid">
          <div><small>{t("chain")}</small><b><bdi dir="ltr">{n.chain_id}</bdi></b></div>
          <div><small>{t("height")}</small><b data-testid="height">{formatNumber(n.height, lang)}</b></div>
          <div><small>{t("blockTime")}</small><b>{n.block_seconds === undefined ? "—" : new Intl.NumberFormat(lang === "fa" ? "fa-IR" : "en-US", { style: "unit", unit: "second" }).format(n.block_seconds)}</b></div>
          <div><small>{t("transactions")}</small><b>{formatNumber(n.tx_count, lang)}</b></div>
          <div><small>{t("supply")}</small><b><Amount value={n.supply} /></b></div>
          <div><small>{t("bonded")}</small><b>{formatPercent(Number(n.bonded) / Number(n.supply), lang)}</b></div>
        </div>
      )}</Load>
      <h2>{t("blocks")}</h2><Load from={blocks}>{(x) => <BlockTable list={x.blocks} />}</Load>
      <h2>{t("transactions")}</h2><Load from={txs}>{(x) => <TxTable list={x.transactions} />}</Load>
    </>
  );
}

function Blocks() {
  const { t } = useLocale(), [page, setPage] = useState<string>();
  const list = useApi<{ blocks: Block[]; next?: string }>(`${API}/blocks?before=${page ?? ""}`, page ? undefined : 3000);
  return <><h1>{t("blocks")}</h1><Load from={list}>{(x) => <><BlockTable list={x.blocks} /><Pager next={x.next} page={page} onChange={setPage} /></>}</Load></>;
}

function Txs({ account }: { account?: string }) {
  const { t } = useLocale(), [page, setPage] = useState<string>();
  const list = useApi<{ transactions: Tx[]; next?: string }>(`${API}/${account ? `accounts/${account}/` : ""}transactions?before=${page ?? ""}`, page ? undefined : 3000);
  const Title = account ? "h2" : "h1";
  return <><Title>{t("transactions")}</Title><Load from={list}>{(x) => <><TxTable list={x.transactions} /><Pager next={x.next} page={page} onChange={setPage} /></>}</Load></>;
}

function BlockPage({ height }: { height: string }) {
  const { t, lang } = useLocale(), [page, setPage] = useState<string>();
  const block = useApi<{ block: Block; transactions: Tx[]; next?: number }>(`${API}/blocks/${encodeURIComponent(height)}?after=${page ?? "-1"}`);
  return (
    <Load from={block}>{({ block: b, transactions, next }) => (
      <>
        <h1>{t("block")} {formatNumber(b.height, lang)}</h1>
        <div className="card"><Facts items={[
          [t("time"), formatTime(b.time, lang)], [t("hash"), <Id value={b.hash} full />], [t("proposer"), <Id value={b.proposer} full />], [t("appHash"), <Id value={b.app_hash} full />],
          [t("gas"), formatNumber(b.gas_used, lang)], [t("transactions"), formatNumber(b.tx_count, lang)],
        ]} /></div>
        <p className="pager">{b.height !== "1" && <a href={link.block(String(BigInt(b.height) - 1n))}>{t("previous")}</a>}<a href={link.block(String(BigInt(b.height) + 1n))}>{t("next")}</a></p>
        <h2>{t("transactions")}</h2><TxTable list={transactions} /><Pager next={next} page={page} onChange={setPage} />
      </>
    )}</Load>
  );
}

const fee = (coins: string) => /^(\d+)uwang$/.exec(coins)?.[1] ?? "0";

function TxPage({ hash }: { hash: string }) {
  const { t, lang } = useLocale(), name = useMessageName();
  const first = useApi<Tx>(`${API}/transactions/${encodeURIComponent(hash)}`, 2000);
  return (
    <Load from={first}>{(x) => (
      <>
        <h1>{t("transaction")}</h1>
        <div className={`notice ${x.state === "committed" ? "good" : x.state === "submitted" ? "" : "bad"}`} role="status">
          <StateBadge state={x.state} /> {t(x.state + "Help")}
          {x.message && <pre>{x.message}</pre>}
        </div>
        <div className="card"><Facts items={[
          [t("hash"), <Id value={x.hash} full />],
          ...(x.transaction ? ([
            [t("block"), <Height value={x.transaction.height} />], [t("time"), formatTime(x.transaction.time, lang)], [t("fee"), <Amount value={fee(x.transaction.fee)} />],
            [t("gas"), `${formatNumber(x.transaction.gas_used, lang)} / ${formatNumber(x.transaction.gas_wanted, lang)}`], [t("memo"), <bdi>{x.transaction.memo || "—"}</bdi>],
          ] as [string, React.ReactNode][]) : [[t("timeout"), formatNumber(x.timeout_height ?? "0", lang)] as [string, React.ReactNode]]),
        ]} /></div>
        {x.transaction?.messages.map((m, i) => (
          <section className="card" key={i}>
            <h2>{name(m["@type"])}</h2>
            <Facts items={Object.entries(m).filter(([k]) => k !== "@type").map(([k, v]) => [k, <Value value={v} />])} />
          </section>
        ))}
      </>
    )}</Load>
  );
}

/** One field of a message. Everything comes from strangers, so it is only ever shown as text. */
function Value({ value }: { value: unknown }) {
  if (typeof value === "string") {
    if (/^wanger1[a-z0-9]{38,58}$/.test(value)) return <Id value={value} href={link.account(value)} full />;
    if (/^wangervaloper1[a-z0-9]{38}$/.test(value)) return <Id value={value} href={link.validator(value)} full />;
    return <bdi>{value}</bdi>;
  }
  const coins = (Array.isArray(value) ? value : [value]) as { denom?: unknown; amount?: unknown }[];
  if (coins.length === 1 && coins[0]?.denom === "uwang" && typeof coins[0].amount === "string" && /^\d+$/.test(coins[0].amount)) return <Amount value={coins[0].amount} />;
  return <pre>{JSON.stringify(value, null, 2)}</pre>;
}

function AccountPage({ address }: { address: string }) {
  const { t, lang } = useLocale(), account = useApi<Account>(`${API}/accounts/${encodeURIComponent(address)}`, 5000);
  return (
    <>
      <h1>{t("account")}</h1>
      <Load from={account}>{(a) => (
        <>
          <div className="card"><Facts items={[
            [t("address"), <Id value={a.address} full />],
            [t("balance"), a.balances.length === 0 ? <Amount value="0" /> : a.balances.map((c) => <div key={c.denom}>{c.denom === "uwang" ? <Amount value={c.amount} /> : <bdi dir="ltr">{c.amount} {c.denom}</bdi>}</div>)],
            [t("sent"), formatNumber(a.sequence, lang)],
          ]} /></div>
          {a.delegations.length > 0 && <><h2>{t("delegations")}</h2><Table caption={t("delegations")} head={[t("validator"), t("amount"), t("rewards")]} rows={a.delegations.map((d) => ({
            key: d.validator, cells: [<Id value={d.validator} href={link.validator(d.validator)} />, <Amount value={d.amount} />, <Amount value={d.reward || "0"} />] }))} /></>}
        </>
      )}</Load>
      <Txs account={address} />
    </>
  );
}

function Validators() {
  const { t, lang } = useLocale(), list = useApi<{ validators: Validator[] }>(`${API}/validators`, 10_000);
  return (
    <>
      <h1>{t("validators")}</h1>
      <Load from={list}>{({ validators }) => {
        const total = validators.filter((v) => v.status === "bonded").reduce((sum, v) => sum + BigInt(v.tokens), 0n);
        const sorted = validators.toSorted((a, b) => (BigInt(b.tokens) > BigInt(a.tokens) ? 1 : -1));
        return <Table caption={t("validators")} head={[t("name"), t("status"), t("stake"), t("share"), t("commission")]} rows={sorted.map((v) => ({
          key: v.address, cells: [
            <a href={link.validator(v.address)}><bdi>{v.moniker || v.address}</bdi></a>, t(v.jailed ? "jailed" : v.status), <Amount value={v.tokens} />,
            v.status === "bonded" ? formatPercent(Number(BigInt(v.tokens) * 10000n / (total || 1n)) / 10000, lang) : "—", formatPercent(v.commission, lang),
          ] }))} />;
      }}</Load>
    </>
  );
}

function ValidatorPage({ address }: { address: string }) {
  const { t, lang } = useLocale(), validator = useApi<Validator>(`${API}/validators/${encodeURIComponent(address)}`, 5000);
  return (
    <Load from={validator}>{(v) => (
      <>
        <h1><bdi>{v.moniker}</bdi></h1>
        <div className="card"><Facts items={[
          [t("address"), <Id value={v.address} full />], [t("consensus"), <Id value={v.consensus_address} full />], [t("status"), t(v.jailed ? "jailed" : v.status)], [t("stake"), <Amount value={v.tokens} />],
          [t("commission"), `${formatPercent(v.commission, lang)} (${t("atMost")} ${formatPercent(v.max_commission, lang)})`], [t("website"), <bdi>{v.website || "—"}</bdi>], [t("details"), <bdi>{v.details || "—"}</bdi>],
        ]} /></div>
        <p className="muted">{t("claimed")}</p>
      </>
    )}</Load>
  );
}

function Tally({ p }: { p: Proposal }) {
  const { t } = useLocale();
  if (!p.tally) return <>—</>;
  return <Facts items={(["yes", "no", "no_with_veto", "abstain"] as const).map((o) => [t(o), <Amount value={p.tally![o]} />])} />;
}

function Proposals() {
  const { t, lang } = useLocale(), [page, setPage] = useState<string>();
  const list = useApi<{ proposals: Proposal[]; next?: number }>(`${API}/proposals?offset=${page ?? 0}`, 5000);
  return (
    <>
      <h1>{t("governance")}</h1>
      <Load from={list}>{(x) => <>
        <Table caption={t("governance")} head={["#", t("title"), t("status"), t("votingEnds")]} rows={x.proposals.map((p) => ({
          key: p.id, cells: [formatNumber(p.id, lang), <a href={`#/proposal/${p.id}`}><bdi>{p.title}</bdi></a>, t(p.status), p.voting_end_time ? formatTime(p.voting_end_time, lang) : "—"] }))} />
        <Pager next={x.next} page={page} onChange={setPage} />
      </>}</Load>
    </>
  );
}

function ProposalPage({ id }: { id: string }) {
  const { t, lang } = useLocale(), proposal = useApi<Proposal>(`${API}/proposals/${encodeURIComponent(id)}`, 5000);
  return (
    <Load from={proposal}>{(p) => (
      <>
        <h1>#{formatNumber(p.id, lang)} <bdi>{p.title}</bdi></h1>
        <div className="card"><Facts items={[
          [t("status"), <>{t(p.status)}{p.failed_reason && <pre>{p.failed_reason}</pre>}</>], [t("proposer"), <Id value={p.proposer} href={link.account(p.proposer)} full />], [t("summary"), <bdi>{p.summary}</bdi>],
          [t("votingEnds"), p.voting_end_time ? formatTime(p.voting_end_time, lang) : "—"], [t("tally"), <Tally p={p} />],
        ]} /></div>
        <h2>{t("effect")}</h2><pre>{JSON.stringify(p.messages, null, 2)}</pre>
      </>
    )}</Load>
  );
}

function Page() {
  const [page, id = ""] = useRoute(), { t } = useLocale();
  switch (page) {
    case "": return <Home />;
    case "blocks": return <Blocks />;
    case "txs": return <Txs />;
    case "block": return <BlockPage key={id} height={id} />;
    case "tx": return <TxPage key={id} hash={id} />;
    case "account": return <AccountPage key={id} address={id} />;
    case "validators": return <Validators />;
    case "validator": return <ValidatorPage key={id} address={id} />;
    case "governance": return <Proposals />;
    case "proposal": return <ProposalPage key={id} id={id} />;
    default: return <p role="alert">{t("notFound")}</p>;
  }
}

function App() {
  const { t } = useLocale();
  return (
    <Shell title={t("explorer")} nav={[["blocks", t("blocks")], ["txs", t("transactions")], ["validators", t("validators")], ["governance", t("governance")]]}>
      <Search /><Page />
    </Shell>
  );
}

createRoot(document.getElementById("root")!).render(<StrictMode><LocaleProvider texts={texts}><App /></LocaleProvider></StrictMode>);
