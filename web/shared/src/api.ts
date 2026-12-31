import { useEffect, useRef, useState } from "react";

/** Answers of the gateway, docs/developers/API_REFERENCE.md. */
export type State = "submitted" | "committed" | "failed" | "rejected" | "expired" | "replaced";
export interface Block { height: string; hash: string; time: string; proposer: string; app_hash: string; tx_count: number; gas_used: string }
export interface Message { "@type": string; [field: string]: unknown }
export interface Tx {
  hash: string; state: State; final: boolean; code?: string; message?: string; timeout_height?: string;
  transaction?: { height: string; index: number; time: string; fee: string; gas_used: string; gas_wanted: string; memo?: string; messages: Message[]; events?: { type: string; attributes: { key: string; value: string }[] }[] };
}
export interface Validator {
  address: string; consensus_address: string; moniker: string; website?: string; details?: string; status: string; jailed: boolean; tokens: string; commission: string; max_commission: string;
}
export interface Coin { denom: string; amount: string }
export interface Account {
  address: string; exists: boolean; account_number: string; sequence: string; balances: Coin[];
  delegations: { validator: string; amount: string; reward: string }[]; unbonding: { validator: string; amount: string; completion_time: string }[];
}
export interface Proposal {
  id: string; title: string; summary: string; status: string; failed_reason?: string; proposer: string; messages: Message[]; deposit: Coin[];
  submit_time: string | null; voting_start_time: string | null; voting_end_time: string | null; tally?: Record<"yes" | "no" | "abstain" | "no_with_veto", string>;
}
export interface NetworkInfo { chain_id: string; height: string; time: string; tx_count: string; supply: string; bonded: string; block_seconds?: number }

export class ApiError extends Error {
  constructor(readonly status: number, readonly code: string, message: string) { super(message); }
}

export async function api<T>(url: string, init?: RequestInit): Promise<T> {
  let res: Response, body: any;
  try {
    res = await fetch(url, { signal: AbortSignal.timeout(20_000), ...init });
    body = await res.json();
  } catch {
    throw new ApiError(0, "unavailable", "the service does not answer");
  }
  if (!res.ok) throw new ApiError(res.status, body.error?.code ?? "error", body.error?.message ?? res.statusText);
  return body as T;
}

export interface Loaded<T> { data?: T; error?: ApiError; reload: () => void }

/** Loads an address and, if refreshMs is given, loads it again and again while the page is visible. Old data stays visible after an error. */
export function useApi<T>(url: string | undefined, refreshMs?: number): Loaded<T> {
  const [state, setState] = useState<{ url?: string; data?: T; error?: ApiError }>({});
  const [round, setRound] = useState(0);
  const latest = useRef(url);
  latest.current = url;
  useEffect(() => {
    if (!url) return;
    let timer: ReturnType<typeof setTimeout> | undefined, stopped = false;
    const load = async () => {
      if (document.visibilityState === "visible") {
        try {
          const data = await api<T>(url);
          if (!stopped) setState({ url, data });
        } catch (error) {
          if (!stopped) setState((old) => ({ ...(old.url === url ? old : { url }), error: error as ApiError }));
        }
      }
      if (!stopped && refreshMs) timer = setTimeout(load, refreshMs);
    };
    void load();
    return () => { stopped = true; clearTimeout(timer); };
  }, [url, refreshMs, round]);
  const reload = () => setRound((n) => n + 1);
  return state.url === url ? { ...state, reload } : { reload };
}
