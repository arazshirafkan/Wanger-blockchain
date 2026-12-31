import type { Lang } from "./i18n.tsx";

export const DECIMALS = 6;
const locale = (lang: Lang) => (lang === "fa" ? "fa-IR" : "en-US");

export const formatNumber = (value: bigint | number | string, lang: Lang): string => new Intl.NumberFormat(locale(lang)).format(BigInt(value));

/** Writes an amount of uwang in WANG, exactly: nothing is rounded. */
export function formatAmount(uwang: bigint | string, lang: Lang): string {
  const value = BigInt(uwang), sign = value < 0n ? "-" : "", size = value < 0n ? -value : value;
  const part = (size % 10n ** 6n).toString().padStart(DECIMALS, "0").replace(/0+$/, "");
  const whole = sign + new Intl.NumberFormat(locale(lang)).format(size / 10n ** 6n);
  if (!part) return whole;
  return lang === "fa" ? `${whole}٫${toPersian(part)}` : `${whole}.${part}`;
}

const toPersian = (digits: string) => digits.replace(/\d/g, (d) => String.fromCharCode(0x06f0 + Number(d)));

/** Reads what a person typed as WANG, with Latin, Persian or Arabic digits. undefined: not an amount. */
export function parseAmount(text: string): bigint | undefined {
  const latin = text.trim()
    .replace(/[۰-۹]/g, (d) => String(d.charCodeAt(0) - 0x06f0)).replace(/[٠-٩]/g, (d) => String(d.charCodeAt(0) - 0x0660)).replace("٫", ".");
  // Separators of thousands are refused: "1,5" means 1.5 to some people and 15 to a program.
  const match = /^(\d{1,15})(?:\.(\d{1,6}))?$/.exec(latin);
  if (!match) return undefined;
  return BigInt(match[1]!) * 10n ** 6n + BigInt((match[2] ?? "").padEnd(DECIMALS, "0"));
}

export const formatTime = (iso: string, lang: Lang): string =>
  new Intl.DateTimeFormat(locale(lang), { dateStyle: "medium", timeStyle: "medium" }).format(new Date(iso));

export const formatPercent = (decimal: string | number, lang: Lang): string =>
  new Intl.NumberFormat(locale(lang), { style: "percent", maximumFractionDigits: 2 }).format(Number(decimal));

export const short = (text: string): string => (text.length > 20 ? `${text.slice(0, 11)}…${text.slice(-6)}` : text);
