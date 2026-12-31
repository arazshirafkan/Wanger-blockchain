import { StrictMode, useCallback, useEffect, useMemo, useRef, useState, type FormEvent, type ReactNode } from "react";
import { createRoot } from "react-dom/client";
import { renderSVG } from "uqr";
import { decodeTx, isAddress, msg, newMnemonic, VoteOption, WangerError, type Any, type Client, type Decoded, type Key, type PreparedTx, type SignedTx } from "@wanger/sdk";
import {
  Amount, api, ApiError, Facts, formatNumber, formatPercent, formatTime, Id, Load, LocaleProvider, MessageNames, parseAmount, Shell, StateBadge, Table, useApi, useLocale, useMessageName, useRoute,
  type Account, type Proposal, type Tx, type Validator,
} from "@wanger/web";
import "@wanger/web/style.css";
import { accountCount, connect, follow, hasWallet, loadNetworks, pending, signAndSubmit, Wallet, type NetworkEntry, type Outcome } from "./core.ts";
import { texts } from "./texts.ts";

const IDLE = 5 * 60_000;

function useErrorText() {
  const { t } = useLocale();
  return useCallback((error: unknown): string => {
    const code = error instanceof WangerError || error instanceof ApiError ? error.code : "error";
    const text = t(code);
    return text === code ? t("error") : text;
  }, [t]);
}

/** A form that runs something slow, cannot be sent twice and shows its error. */
function Form({ action, label, children, danger }: { action: (data: FormData) => Promise<string | void>; label: string; children: ReactNode; danger?: boolean }) {
  const { t } = useLocale(), say = useErrorText();
  const [busy, setBusy] = useState(false), [error, setError] = useState("");
  const submit = async (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    if (busy) return;
    const data = new FormData(e.currentTarget);
    setBusy(true);
    setError("");
    try {
      setError((await action(data)) ?? "");
    } catch (x) {
      setError(say(x));
    } finally {
      setBusy(false);
    }
  };
  return (
    <form onSubmit={submit} autoComplete="off">
      {children}
      {error && <p className="notice bad" role="alert">{error}</p>}
      <div className="actions"><button className={danger ? "danger" : undefined} disabled={busy}>{busy ? t("working") : label}</button></div>
    </form>
  );
}

function NewPassword() {
  const { t } = useLocale();
  return (
    <>
      <label>{t("password")}<input name="password" type="password" required autoComplete="new-password" /></label>
      <label>{t("repeat")}<input name="repeat" type="password" required autoComplete="new-password" /></label>
      <p className="muted">{t("passwordHelp")}</p>
    </>
  );
}

function Setup({ onReady }: { onReady: (w: Wallet) => void }) {
  const { t } = useLocale();
  const [step, setStep] = useState<"start" | "show" | "check" | "import">("start"), [words, setWords] = useState("");
  // Three words prove that the phrase is on paper.
  const asked = useMemo(() => {
    const all = new Set<number>();
    while (all.size < 3) all.add(crypto.getRandomValues(new Uint8Array(1))[0]! % 24);
    return [...all].sort((a, b) => a - b);
  }, []);
  const finish = async (phrase: string, data: FormData) => {
    const password = String(data.get("password"));
    if (password.length < 12) return t("short");
    if (password !== data.get("repeat")) return t("different");
    try {
      onReady(await Wallet.create(phrase, password));
      setWords("");
    } catch (error) {
      if (error instanceof Error && error.message === "invalid phrase") return t("badPhrase");
      throw error;
    }
  };
  const back = <button type="button" className="second" onClick={() => { setStep("start"); setWords(""); }}>{t("back")}</button>;
  return (
    <div className="card narrow">
      {step === "start" && <>
        <h1>{t("welcome")}</h1><p>{t("welcomeText")}</p>
        <div className="actions"><button onClick={() => { setWords(newMnemonic()); setStep("show"); }}>{t("create")}</button><button className="second" onClick={() => setStep("import")}>{t("import")}</button></div>
      </>}
      {step === "show" && <>
        <h1>{t("phrase")}</h1><p>{t("phraseHelp")}</p>
        <ol className="words" data-testid="words">{words.split(" ").map((w, i) => <li key={i}>{w}</li>)}</ol>
        <div className="actions"><button onClick={() => setStep("check")}>{t("written")}</button>{back}</div>
      </>}
      {step === "check" && <>
        <h1>{t("phrase")}</h1>
        <Form label={t("create")} action={async (data) => {
          const list = words.split(" ");
          if (asked.some((i) => String(data.get(`w${i}`)).trim().toLowerCase() !== list[i])) return t("wrongWords");
          return finish(words, data);
        }}>
          {asked.map((i) => <label key={i}>{t("wordNumber", { n: i + 1 })}<input name={`w${i}`} dir="ltr" required autoCapitalize="none" spellCheck={false} data-word={i} /></label>)}
          <NewPassword />
        </Form>
        <div className="actions">{back}</div>
      </>}
      {step === "import" && <>
        <h1>{t("import")}</h1>
        <Form label={t("import")} action={(data) => finish(String(data.get("phrase")), data)}>
          <label>{t("phrase")}<textarea name="phrase" dir="ltr" rows={3} required autoCapitalize="none" spellCheck={false} /></label>
          <NewPassword />
        </Form>
        <div className="actions">{back}</div>
      </>}
    </div>
  );
}

function Unlock({ onReady }: { onReady: (w: Wallet) => void }) {
  const { t } = useLocale();
  return (
    <div className="card narrow">
      <h1>{t("unlock")}</h1>
      <Form label={t("unlock")} action={async (data) => {
        let wallet: Wallet;
        try { wallet = await Wallet.open(String(data.get("password"))); } catch { return t("wrongPassword"); }
        onReady(wallet);
      }}>
        <label>{t("password")}<input name="password" type="password" required autoFocus autoComplete="current-password" /></label>
      </Form>
    </div>
  );
}

interface Session { client: Client; network: NetworkEntry; key: Key; account: ReturnType<typeof useApi<Account>>; propose: (messages: Any[], memo?: string) => Promise<void> }

/** What a decoded message does, in words. undefined: the wallet must not sign it. */
function MessageFacts({ message }: { message: Decoded["messages"][number] }) {
  const { t } = useLocale(), name = useMessageName();
  const v = message.value as any;
  if (!v) return <p className="notice bad" role="alert">{t("unknown")} <bdi dir="ltr">{message.type}</bdi></p>;
  const items: [string, ReactNode][] = [];
  if (v.toAddress) items.push([t("to"), <Id value={v.toAddress} full />]);
  if (v.validatorAddress) items.push([t("validator"), <Id value={v.validatorAddress} full />]);
  if (v.proposalId !== undefined) items.push(["#", String(v.proposalId)], [t("option"), t(["", "yes", "abstain", "no", "no_with_veto"][v.option] ?? "unknown")]);
  for (const c of v.amount === undefined ? [] : Array.isArray(v.amount) ? v.amount : [v.amount]) items.push([t("amount"), c.denom === "uwang" ? <Amount value={c.amount} /> : `${c.amount} ${c.denom}`]);
  return <><h2>{name(message.type)}</h2><Facts items={items} /></>;
}

function Review({ prepared, client, network, onSign, onCancel }: { prepared: PreparedTx; client: Client; network: NetworkEntry; onSign: () => Promise<void>; onCancel: () => void }) {
  const { t, lang } = useLocale(), box = useRef<HTMLDialogElement>(null);
  const decoded = useMemo(() => decodeTx(prepared.unsigned), [prepared]);
  useEffect(() => { box.current?.showModal(); }, []);
  const known = decoded.messages.every((m) => m.value !== undefined);
  return (
    <dialog ref={box} className="card" aria-labelledby="review" onCancel={(e) => { e.preventDefault(); onCancel(); }}>
      <h1 id="review">{t("reviewTitle")}</h1>
      <p className="muted">{t("reviewHelp")}</p>
      {decoded.messages.map((m, i) => <MessageFacts key={i} message={m} />)}
      <h2>{t("fee")}</h2>
      <Facts items={[
        [t("from"), <Id value={prepared.sender} full />], [t("fee"), <Amount value={decoded.fee} />], [t("memo"), <bdi>{decoded.memo || "—"}</bdi>],
        [t("network"), <bdi>{network.name} ({client.chainId})</bdi>], [t("timeout"), formatNumber(decoded.timeoutHeight, lang)],
      ]} />
      {known && <Form label={t("sign")} action={onSign}>{null}</Form>}
      <div className="actions"><button className="second" onClick={onCancel}>{t("cancel")}</button></div>
    </dialog>
  );
}

function Home({ s }: { s: Session }) {
  const { t, lang } = useLocale(), say = useErrorText();
  const history = useApi<{ transactions: Tx[] }>(`${s.network.api}/v1/accounts/${s.key.address}/transactions`, 4000);
  const [notice, setNotice] = useState(""), [busy, setBusy] = useState(false);
  const fund = async () => {
    setBusy(true);
    setNotice("");
    try {
      await api(`${s.network.faucet}/v1/fund`, { method: "POST", headers: { "content-type": "application/json" }, body: JSON.stringify({ address: s.key.address }), signal: AbortSignal.timeout(60_000) });
      setNotice(t("faucetDone"));
      s.account.reload();
    } catch (x) {
      setNotice(x instanceof ApiError && x.code === "empty" ? t("empty_faucet") : say(x));
    } finally {
      setBusy(false);
    }
  };
  const sum = (list: { amount?: string; reward?: string }[], field: "amount" | "reward") => list.reduce((n, x) => n + BigInt(x[field] || 0), 0n);
  return (
    <>
      <p><Id value={s.key.address} full /></p>
      <Load from={s.account}>{(a) => (
        <>
          <div className="grid">
            <div><small>{t("balance")}</small><b data-testid="balance"><Amount value={a.balances.find((c) => c.denom === "uwang")?.amount ?? "0"} /></b></div>
            <div><small>{t("staked")}</small><b data-testid="staked"><Amount value={sum(a.delegations, "amount")} /></b></div>
            <div><small>{t("rewards")}</small><b><Amount value={sum(a.delegations, "reward")} /></b></div>
            <div><small>{t("unbonding")}</small><b><Amount value={sum(a.unbonding, "amount")} /></b></div>
          </div>
          {/* Vouchers of other chains are shown with their full name: the path is what counts. */}
          {a.balances.filter((c) => c.denom !== "uwang").map((c) => <p key={c.denom}><bdi dir="ltr">{c.amount} {c.denom}</bdi></p>)}
        </>
      )}</Load>
      {s.network.faucet && <button className="second" disabled={busy} onClick={fund}>{busy ? t("working") : t("faucet")}</button>}
      {notice && <p className="notice" role="status">{notice}</p>}
      <h2>{t("history")}</h2>
      <Load from={history}>{(x) => <Table caption={t("history")} head={["#", "", "", ""]} rows={x.transactions.map((tx) => ({
        key: tx.hash, cells: [<Id value={tx.hash} />, <MessageNames messages={tx.transaction?.messages ?? []} />, <StateBadge state={tx.state} />, tx.transaction && formatTime(tx.transaction.time, lang)],
      }))} />}</Load>
    </>
  );
}

function Send({ s }: { s: Session }) {
  const { t } = useLocale();
  return (
    <div className="card narrow">
      <h1>{t("send")}</h1>
      <Form label={t("review")} action={async (data) => {
        const to = String(data.get("to")).trim(), amount = parseAmount(String(data.get("amount")));
        if (!isAddress(to)) return t("badAddress");
        if (!amount) return t("badAmount");
        await s.propose([msg.send(s.key.address, to, amount)], String(data.get("memo")));
      }}>
        <label>{t("to")}<input name="to" dir="ltr" required spellCheck={false} autoCapitalize="none" /></label>
        <label>{t("amount")}<input name="amount" dir="ltr" inputMode="decimal" required /></label>
        <label>{t("memo")}<input name="memo" maxLength={200} /></label>
      </Form>
    </div>
  );
}

function Receive({ s }: { s: Session }) {
  const { t } = useLocale();
  const src = useMemo(() => "data:image/svg+xml," + encodeURIComponent(renderSVG(s.key.address)), [s.key]);
  return <div className="card narrow"><h1>{t("receive")}</h1><p>{t("yourAddress")} (<bdi dir="ltr">{s.client.chainId}</bdi>)</p><img className="qr" src={src} alt="QR" /><p data-testid="address"><Id value={s.key.address} full /></p></div>;
}

function Stake({ s }: { s: Session }) {
  const { t, lang } = useLocale(), list = useApi<{ validators: Validator[] }>(`${s.network.api}/v1/validators`, 10_000);
  return (
    <>
      <h1>{t("stake")}</h1><p className="notice">{t("stakeHelp")}</p>
      <Load from={list}>{({ validators }) => (
        <Load from={s.account}>{(a) => {
          const mine = new Map(a.delegations.map((d) => [d.validator, d]));
          const earning = a.delegations.filter((d) => BigInt(d.reward || 0) > 0n);
          return (
            <>
              <Table caption={t("validator")} head={[t("validator"), t("commission"), t("staked"), t("rewards")]} rows={validators.map((v) => ({
                key: v.address, cells: [<bdi>{v.moniker}{v.jailed && " ⚠"}</bdi>, formatPercent(v.commission, lang), <Amount value={mine.get(v.address)?.amount ?? "0"} />, <Amount value={mine.get(v.address)?.reward || "0"} />],
              }))} />
              <div className="card narrow">
                <Form label={t("review")} action={async (data) => {
                  const amount = parseAmount(String(data.get("amount"))), validator = String(data.get("validator"));
                  if (!amount) return t("badAmount");
                  await s.propose([(data.get("what") === "undelegate" ? msg.undelegate : msg.delegate)(s.key.address, validator, amount)]);
                }}>
                  <label>{t("stake")}<select name="what"><option value="delegate">{t("delegate")}</option><option value="undelegate">{t("undelegate")}</option></select></label>
                  <label>{t("validator")}<select name="validator">{validators.map((v) => <option key={v.address} value={v.address}>{v.moniker}</option>)}</select></label>
                  <label>{t("amount")}<input name="amount" dir="ltr" inputMode="decimal" required /></label>
                </Form>
                {earning.length > 0 && <Form label={t("withdraw")} action={() => s.propose(earning.map((d) => msg.withdrawRewards(s.key.address, d.validator)))}>{null}</Form>}
              </div>
            </>
          );
        }}</Load>
      )}</Load>
    </>
  );
}

const options = { yes: VoteOption.YES, no: VoteOption.NO, no_with_veto: VoteOption.NO_WITH_VETO, abstain: VoteOption.ABSTAIN };

function Vote({ s }: { s: Session }) {
  const { t, lang } = useLocale(), list = useApi<{ proposals: Proposal[] }>(`${s.network.api}/v1/proposals`, 5000);
  return (
    <>
      <h1>{t("vote")}</h1>
      <Load from={list}>{({ proposals }) => {
        const open = proposals.filter((p) => p.status === "voting_period");
        if (open.length === 0) return <p>{t("noProposals")}</p>;
        return open.map((p) => (
          <section className="card" key={p.id}>
            <h2>#{formatNumber(p.id, lang)} <bdi>{p.title}</bdi></h2><p><bdi>{p.summary}</bdi></p>
            <p>{t("ends")}: {p.voting_end_time && formatTime(p.voting_end_time, lang)}</p>
            <pre>{JSON.stringify(p.messages, null, 2)}</pre>
            <Form label={t("review")} action={(data) => s.propose([msg.vote(s.key.address, BigInt(p.id), options[data.get("option") as keyof typeof options])])}>
              <label>{t("option")}<select name="option">{Object.keys(options).map((o) => <option key={o} value={o}>{t(o)}</option>)}</select></label>
            </Form>
          </section>
        ));
      }}</Load>
    </>
  );
}

function Settings({ onWallet }: { onWallet: (w: Wallet | undefined) => void }) {
  const { t } = useLocale(), [words, setWords] = useState("");
  const password = <label>{t("password")}<input name="password" type="password" required autoComplete="current-password" /></label>;
  return (
    <div className="narrow">
      <h1>{t("settings")}</h1><p>{t("autolock")}</p>
      <div className="card">
        <h2>{t("phrase")}</h2>
        {words ? <><p>{t("phraseHelp")}</p><ol className="words">{words.split(" ").map((w, i) => <li key={i}>{w}</li>)}</ol><button onClick={() => setWords("")}>{t("hide")}</button></>
          : <Form label={t("show")} action={async (data) => { try { setWords(await Wallet.phrase(String(data.get("password")))); } catch { return t("wrongPassword"); } }}>{password}</Form>}
      </div>
      {accountCount() < 20 && <div className="card"><h2>{t("addAccount")}</h2>
        <Form label={t("addAccount")} action={async (data) => { let w: Wallet; try { w = await Wallet.addAccount(String(data.get("password"))); } catch { return t("wrongPassword"); } onWallet(w); }}>{password}</Form></div>}
      <div className="card"><h2>{t("remove")}</h2><p className="notice bad">{t("removeHelp")}</p>
        <Form danger label={t("remove")} action={async () => { Wallet.remove(); onWallet(undefined); }}>
          <label className="check"><input type="checkbox" required /> {t("removeCheck")}</label>
        </Form></div>
    </div>
  );
}

interface Waiting { tx: SignedTx; outcome?: Outcome }

function Open({ wallet, client, network, index, onWallet }: { wallet: Wallet; client: Client; network: NetworkEntry; index: number; onWallet: (w: Wallet | undefined) => void }) {
  const { t } = useLocale(), [page] = useRoute(), key = wallet.keys[index]!;
  const account = useApi<Account>(`${network.api}/v1/accounts/${key.address}`, 4000);
  const [prepared, setPrepared] = useState<PreparedTx>(), [waiting, setWaiting] = useState<Waiting | undefined>(() => {
    const tx = pending.get(client.chainId, key.address);
    return tx && { tx };
  });
  const open = waiting && !waiting.outcome ? waiting.tx : undefined;
  useEffect(() => {
    if (!open) return;
    const stop = new AbortController();
    void follow(client, open, stop.signal).then((outcome) => {
      if (outcome) setWaiting({ tx: open, outcome });
      account.reload();
    });
    return () => stop.abort();
  }, [open, client]);
  const s: Session = {
    client, network, key, account,
    propose: async (messages, memo = "") => {
      if (pending.get(client.chainId, key.address)) throw new WangerError("rejected", "pending");
      setPrepared(await client.prepare(key, messages, { memo }));
    },
  };
  const pages: Record<string, () => ReactNode> = {
    "": () => <Home s={s} />, send: () => <Send s={s} />, receive: () => <Receive s={s} />, stake: () => <Stake s={s} />, vote: () => <Vote s={s} />, settings: () => <Settings onWallet={onWallet} />,
  };
  return (
    <>
      {waiting && (
        <div className={`notice ${waiting.outcome === "committed" ? "good" : waiting.outcome ? "bad" : ""}`} role="status" data-testid="transaction">
          <p><StateBadge state={waiting.outcome ?? "submitted"} /> {t(waiting.outcome ? waiting.outcome + "Help" : "pending")}</p>
          <p><Id value={waiting.tx.hash} full /></p>
          {waiting.outcome && <button className="second" onClick={() => setWaiting(undefined)}>{t("dismiss")}</button>}
        </div>
      )}
      {open && page && !["receive", "settings"].includes(page) ? <p>{t("pendingFirst")}</p> : (pages[page ?? ""] ?? pages[""]!)()}
      {prepared && <Review prepared={prepared} client={client} network={network} onCancel={() => setPrepared(undefined)} onSign={async () => {
        const tx = await signAndSubmit(client, key, prepared);
        setPrepared(undefined);
        setWaiting({ tx });
        location.hash = "/";
      }} />}
    </>
  );
}

function App() {
  const { t } = useLocale(), say = useErrorText();
  const [wallet, setWallet] = useState<Wallet>(), [networks, setNetworks] = useState<NetworkEntry[]>([]), [chosen, choose] = useState(0), [index, setIndex] = useState(0);
  const [client, setClient] = useState<Client>(), [error, setError] = useState<unknown>(), [round, setRound] = useState(0);
  const network = networks[chosen];
  useEffect(() => { loadNetworks().then(setNetworks, setError); }, []);
  useEffect(() => {
    setClient(undefined);
    setError(undefined);
    let old = false;
    if (network) connect(network).then((c) => { if (!old) setClient(c); }, (x) => { if (!old) setError(x); });
    return () => { old = true; };
  }, [network, round]);
  useEffect(() => {
    if (!wallet) return;
    const lock = () => { wallet.lock(); setWallet(undefined); };
    let last = Date.now();
    const used = () => { last = Date.now(); };
    const timer = setInterval(() => { if (Date.now() - last > IDLE) lock(); }, 5000);
    const events = ["pointerdown", "keydown"] as const;
    events.forEach((e) => addEventListener(e, used));
    return () => { clearInterval(timer); events.forEach((e) => removeEventListener(e, used)); };
  }, [wallet]);
  const replace = (next: Wallet | undefined) => { wallet?.lock(); setWallet(next); setIndex(next ? next.keys.length - 1 : 0); location.hash = "/"; };
  const nav: [string, string][] = wallet ? [["", t("home")], ["send", t("send")], ["receive", t("receive")], ["stake", t("stake")], ["vote", t("vote")], ["settings", t("settings")]] : [];
  return (
    <Shell title={t("wallet")} nav={nav} aside={<>
      {networks.length > 1 && <select className="plain" aria-label={t("network")} value={chosen} onChange={(e) => choose(Number(e.target.value))}>{networks.map((n, i) => <option key={n.chainId} value={i}>{n.name}</option>)}</select>}
      {wallet && wallet.keys.length > 1 && <select aria-label={t("home")} value={index} onChange={(e) => setIndex(Number(e.target.value))}>{wallet.keys.map((k, i) => <option key={k.address} value={i}>{t("account", { n: i + 1 })}</option>)}</select>}
      {wallet && <button className="second" onClick={() => { wallet.lock(); setWallet(undefined); }}>{t("lock")}</button>}
    </>}>
      {error !== undefined && <div className="notice bad" role="alert"><p>{say(error)}</p><button onClick={() => setRound((n) => n + 1)}>{t("retry")}</button></div>}
      {!wallet ? (hasWallet() ? <Unlock onReady={setWallet} /> : <Setup onReady={setWallet} />)
        : client && network ? <Open key={`${client.chainId}/${wallet.keys[index]!.address}`} wallet={wallet} client={client} network={network} index={index} onWallet={replace} />
        : error === undefined && <p role="status">{t("loading")}</p>}
    </Shell>
  );
}

createRoot(document.getElementById("root")!).render(<StrictMode><LocaleProvider texts={texts}><App /></LocaleProvider></StrictMode>);
