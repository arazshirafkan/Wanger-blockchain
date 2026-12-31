import { createContext, useContext, useEffect, useState, type ReactNode } from "react";

export type Lang = "en" | "fa";
/** Each text in English and Persian. {name} is replaced. */
export type Dictionary = Record<string, readonly [en: string, fa: string]>;

const common = {
  testnet: ["Test network. These tokens have no value.", "شبکهٔ آزمایشی. این توکن‌ها هیچ ارزشی ندارند."],
  language: ["فارسی", "English"],
  loading: ["Loading…", "در حال بارگذاری…"],
  error: ["Something went wrong", "مشکلی پیش آمد"],
  retry: ["Try again", "تلاش دوباره"],
  notFound: ["Not found on this chain", "در این زنجیره پیدا نشد"],
  offline: ["The service does not answer. What you see may be old.", "سرویس پاسخ نمی‌دهد. ممکن است اطلاعات قدیمی باشد."],
  copy: ["Copy", "رونوشت"],
  copied: ["Copied", "رونوشت شد"],
  more: ["Older", "قدیمی‌تر"],
  first: ["Newest", "جدیدترین"],
  empty: ["Nothing here yet", "هنوز چیزی اینجا نیست"],
  skip: ["Skip to content", "رفتن به محتوا"],
  submitted: ["Pending", "در انتظار"],
  committed: ["Final", "نهایی"],
  failed: ["Failed", "ناموفق"],
  rejected: ["Refused", "ردشده"],
  expired: ["Expired", "منقضی"],
  replaced: ["Replaced", "جایگزین‌شده"],
  uncertain: ["Not known yet", "هنوز نامعلوم"],
  submittedHelp: ["A node has it, but it is in no block yet. It can still fail.", "یک گره آن را دارد، ولی هنوز در هیچ بلوکی نیست و ممکن است ناموفق شود."],
  committedHelp: ["In a block. It cannot be undone.", "در بلوک ثبت شده و برگشت‌پذیر نیست."],
  failedHelp: ["In a block, but it had no effect. The fee was charged.", "در بلوک ثبت شده ولی اثری نداشته است. کارمزد کسر شده است."],
  rejectedHelp: ["The network did not take it. Nothing was charged.", "شبکه آن را نپذیرفت. چیزی کسر نشده است."],
  expiredHelp: ["It was in no block in time and can never be executed. Nothing was charged.", "به‌موقع در بلوکی قرار نگرفت و دیگر هرگز اجرا نمی‌شود. چیزی کسر نشده است."],
  replacedHelp: ["Another transaction of this account took its place. It can never be executed.", "تراکنش دیگری از همین حساب جای آن را گرفت. هرگز اجرا نمی‌شود."],
  msgSend: ["Transfer", "انتقال"],
  msgDelegate: ["Delegate", "واگذاری سهام"],
  msgUndelegate: ["Undelegate", "بازپس‌گیری سهام"],
  msgBeginRedelegate: ["Move stake", "جابه‌جایی سهام"],
  msgWithdrawDelegatorReward: ["Withdraw rewards", "برداشت پاداش"],
  msgVote: ["Vote", "رأی"],
  msgSubmitProposal: ["New proposal", "پیشنهاد جدید"],
  msgCreateDid: ["Create identity", "ساخت شناسه"],
  msgRegisterAsset: ["Register asset", "ثبت دارایی"],
  msgTransferAsset: ["Transfer asset", "انتقال دارایی"],
} satisfies Dictionary;

type Vars = Record<string, string | number>;
interface Locale { lang: Lang; setLang: (l: Lang) => void; t: (key: string, vars?: Vars) => string }
const Context = createContext<Locale | undefined>(undefined);

function initial(): Lang {
  const saved = localStorage.getItem("lang");
  if (saved === "en" || saved === "fa") return saved;
  return navigator.language.startsWith("fa") ? "fa" : "en";
}

export function LocaleProvider({ texts, children }: { texts: Dictionary; children: ReactNode }) {
  const [lang, setLang] = useState<Lang>(initial);
  useEffect(() => {
    document.documentElement.lang = lang;
    document.documentElement.dir = lang === "fa" ? "rtl" : "ltr";
    localStorage.setItem("lang", lang);
  }, [lang]);
  const all: Dictionary = { ...common, ...texts };
  const t = (key: string, vars: Vars = {}) => {
    const text = all[key]?.[lang === "en" ? 0 : 1] ?? key;
    return text.replace(/\{(\w+)\}/g, (_, name: string) => String(vars[name] ?? ""));
  };
  return <Context.Provider value={{ lang, setLang, t }}>{children}</Context.Provider>;
}

export function useLocale(): Locale {
  const locale = useContext(Context);
  if (!locale) throw new Error("no LocaleProvider");
  return locale;
}
