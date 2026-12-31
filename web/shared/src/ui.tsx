import { useEffect, useState, type ReactNode } from "react";
import type { Loaded, Message, State } from "./api.ts";
import { formatAmount, short } from "./format.ts";
import { useLocale } from "./i18n.tsx";

/** The part of the address after #. */
export function useRoute(): string[] {
  const read = () => location.hash.replace(/^#\/?/, "").split("?")[0]!.split("/").map(decodeURIComponent);
  const [route, setRoute] = useState(read);
  useEffect(() => {
    const change = () => { setRoute(read()); window.scrollTo(0, 0); };
    addEventListener("hashchange", change);
    return () => removeEventListener("hashchange", change);
  }, []);
  return route;
}

export function Shell({ title, nav, aside, children }: { title: string; nav: [href: string, label: string][]; aside?: ReactNode; children: ReactNode }) {
  const { t, lang, setLang } = useLocale(), [current] = useRoute();
  return (
    <>
      <a className="skip" href="#content" onClick={(e) => { e.preventDefault(); document.getElementById("content")?.focus(); }}>{t("skip")}</a>
      <p className="banner" role="note">{t("testnet")}</p>
      <header>
        <a className="brand" href="#/"><img src="/icon.svg" alt="" width="28" height="28" /> {title}</a>
        <nav>
          {nav.map(([href, label]) => <a key={href} href={`#/${href}`} aria-current={current === href ? "page" : undefined}>{label}</a>)}
        </nav>
        <span className="grow" />
        {aside}
        <button className="plain" lang={lang === "en" ? "fa" : "en"} onClick={() => setLang(lang === "en" ? "fa" : "en")}>{t("language")}</button>
      </header>
      <main id="content" tabIndex={-1}>{children}</main>
    </>
  );
}

export function Load<T>({ from, children }: { from: Loaded<T>; children: (data: T) => ReactNode }) {
  const { t } = useLocale();
  if (from.data === undefined) {
    if (!from.error) return <p role="status">{t("loading")}</p>;
    return (
      <div className="notice bad" role="alert">
        <p>{from.error.status === 404 ? t("notFound") : t("error")}</p>
        {from.error.status !== 404 && <button onClick={from.reload}>{t("retry")}</button>}
      </div>
    );
  }
  return <>{from.error && <p className="notice bad" role="alert">{t("offline")}</p>}{children(from.data)}</>;
}

const marks: Record<string, string> = { committed: "✓", submitted: "…", uncertain: "?" };
export function StateBadge({ state }: { state: State | "uncertain" }) {
  const { t } = useLocale();
  return <span className={`badge ${state}`} title={t(state + "Help")}>{marks[state] ?? "✕"} {t(state)}</span>;
}

export function Amount({ value }: { value: bigint | string }) {
  const { lang } = useLocale();
  return <bdi className="amount">{formatAmount(value, lang)} <small>WANG</small></bdi>;
}

/** Hashes and addresses are always written from left to right. */
export function Id({ value, href, full }: { value: string; href?: string; full?: boolean }) {
  const { t } = useLocale();
  const [copied, setCopied] = useState(false);
  const text = <bdi dir="ltr" className="id" title={value}>{full ? value : short(value)}</bdi>;
  return (
    <span className="idbox">
      {href ? <a href={href}>{text}</a> : text}
      {full && (
        <button className="plain" onClick={() => navigator.clipboard.writeText(value).then(() => { setCopied(true); setTimeout(() => setCopied(false), 1500); }, () => undefined)}>
          {copied ? t("copied") : t("copy")}
        </button>
      )}
    </span>
  );
}

export function Table({ head, rows, caption }: { head: string[]; rows: { key: string; cells: ReactNode[] }[]; caption: string }) {
  const { t } = useLocale();
  if (rows.length === 0) return <p className="muted">{t("empty")}</p>;
  return (
    <div className="scroll">
      <table>
        <caption className="hidden">{caption}</caption>
        <thead><tr>{head.map((h) => <th key={h} scope="col">{h}</th>)}</tr></thead>
        <tbody>{rows.map((r) => <tr key={r.key}>{r.cells.map((c, i) => <td key={i} data-label={head[i]}>{c}</td>)}</tr>)}</tbody>
      </table>
    </div>
  );
}

export function Facts({ items }: { items: [string, ReactNode][] }) {
  return <dl>{items.map(([name, value]) => <div key={name}><dt>{name}</dt><dd>{value}</dd></div>)}</dl>;
}

export function Pager({ next, page, onChange }: { next: string | number | undefined; page: string | undefined; onChange: (page: string | undefined) => void }) {
  const { t } = useLocale();
  if (next === undefined && page === undefined) return null;
  return (
    <p className="pager">
      <button disabled={page === undefined} onClick={() => onChange(undefined)}>{t("first")}</button>
      <button disabled={next === undefined} onClick={() => onChange(String(next))}>{t("more")}</button>
    </p>
  );
}

/** The name of a message type for people; an unknown one is shown as it is. */
export function useMessageName(): (type: string) => string {
  const { t } = useLocale();
  return (type) => {
    const name = type.split(".").pop() ?? type, key = name.replace(/^M/, "m"), text = t(key);
    return text === key ? name : text;
  };
}

export function MessageNames({ messages }: { messages: Message[] }) {
  const name = useMessageName();
  if (messages.length === 0) return <>—</>;
  return <>{name(messages[0]!["@type"])}{messages.length > 1 && ` +${messages.length - 1}`}</>;
}
