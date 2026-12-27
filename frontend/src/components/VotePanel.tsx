import { useEffect, useId, useState } from "react";
import { CircleAlert, CircleCheck, Coins, LoaderCircle, Lock } from "lucide-react";
import { api } from "../lib/api";
import { compact, pct } from "../lib/format";
import type { Market, User, VoteResponse } from "../lib/types";
import { getUserId, notifyUserUpdated, USER_UPDATED_EVENT } from "../lib/user";
import { outcomeColor } from "./ProbabilityBar";

const QUICK = [10, 25, 50, 100];

function defaultOutcomeId(m: Market): string {
  if (m.type === "binary") return m.outcomes.find((o) => o.id === "yes")?.id ?? m.outcomes[0]?.id ?? "";
  return [...m.outcomes].sort((a, b) => b.probability - a.probability)[0]?.id ?? "";
}

export default function VotePanel({
  market,
  initialOutcomeId,
  onVoted,
}: {
  market: Market;
  initialOutcomeId?: string;
  onVoted?: (r: VoteResponse) => void;
}) {
  const has = (id?: string): id is string => !!id && market.outcomes.some((o) => o.id === id);
  const [outcomeId, setOutcomeId] = useState<string>(() =>
    has(initialOutcomeId) ? initialOutcomeId : defaultOutcomeId(market),
  );
  const [stake, setStake] = useState(25);
  const [user, setUser] = useState<User | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const [result, setResult] = useState<{ ok: boolean; text: string } | null>(null);
  const sliderId = useId();

  // Sync selection when the parent preselects an outcome.
  useEffect(() => {
    if (has(initialOutcomeId)) {
      setOutcomeId(initialOutcomeId);
      setResult(null);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [initialOutcomeId]);

  // Your points (refetch after any vote anywhere).
  useEffect(() => {
    let alive = true;
    const load = () => {
      api
        .user(getUserId())
        .then((u) => {
          if (alive) setUser(u);
        })
        .catch(() => {});
    };
    load();
    window.addEventListener(USER_UPDATED_EVENT, load);
    return () => {
      alive = false;
      window.removeEventListener(USER_UPDATED_EVENT, load);
    };
  }, []);

  useEffect(() => {
    if (!result?.ok) return;
    const t = window.setTimeout(() => setResult(null), 6000);
    return () => window.clearTimeout(t);
  }, [result]);

  const selected =
    market.outcomes.find((o) => o.id === outcomeId) ??
    market.outcomes.find((o) => o.id === defaultOutcomeId(market));
  const selIndex = selected ? market.outcomes.indexOf(selected) : 0;
  const open = market.status === "open";
  const maxStake = user ? Math.max(0, Math.min(100, Math.floor(user.points))) : 100;
  const noPoints = user !== null && maxStake < 1;
  const s = Math.max(1, Math.min(stake, Math.max(1, maxStake)));
  const prob = Math.max(selected?.probability ?? 0.5, 0.01);
  const payout = Math.round(s / prob);
  const binary = market.type === "binary";
  const color = selected && binary ? outcomeColor(selected, selIndex) : "#5b7cfa";
  const canVote = open && !noPoints && !!selected && !submitting;

  const pick = (id: string) => {
    setOutcomeId(id);
    if (result && !result.ok) setResult(null);
  };

  async function submit() {
    if (!selected || !canVote) return;
    setSubmitting(true);
    setResult(null);
    try {
      const resp = await api.vote(market.id, { userId: getUserId(), outcomeId: selected.id, stake: s });
      setUser(resp.user);
      setResult({
        ok: true,
        text: `Voted ${selected.label} · ${resp.vote.stake} pts at ${pct(resp.vote.probabilityAtVote)}`,
      });
      notifyUserUpdated();
      onVoted?.(resp);
    } catch (e) {
      setResult({ ok: false, text: e instanceof Error ? e.message : "Vote failed" });
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <section className="card overflow-hidden" aria-label="Vote on this market">
      <div className="flex items-center justify-between gap-2 border-b border-line px-4 py-3">
        <h2 className="text-sm font-semibold">Cast your vote</h2>
        <span
          className="inline-flex items-center gap-1.5 rounded-full bg-surface-2 px-2.5 py-1 text-xs text-muted"
          title="Your points"
        >
          <Coins className="h-3.5 w-3.5 text-warn" aria-hidden />
          <span className="num font-semibold text-ink">{user ? compact(user.points) : "—"}</span>
          pts
        </span>
      </div>

      <div className="space-y-4 p-4">
        {!open && (
          <div className="flex items-center gap-2 rounded-lg bg-surface-2 px-3 py-2 text-xs text-muted">
            <Lock className="h-3.5 w-3.5 shrink-0" aria-hidden />
            This market is {market.status} — voting is disabled.
          </div>
        )}

        {binary ? (
          <div className="grid grid-cols-2 gap-2">
            {market.outcomes.map((o) => {
              const active = selected?.id === o.id;
              const isYes = o.id === "yes";
              return (
                <button
                  key={o.id}
                  type="button"
                  disabled={!open}
                  aria-pressed={active}
                  onClick={() => pick(o.id)}
                  className={`flex flex-col items-center rounded-xl border px-3 py-2.5 transition-all disabled:cursor-not-allowed disabled:opacity-60 ${
                    active
                      ? isYes
                        ? "border-yes bg-yes text-white shadow-lg shadow-yes/20"
                        : "border-no bg-no text-white shadow-lg shadow-no/20"
                      : isYes
                        ? "border-yes/30 bg-yes/10 text-yes hover:bg-yes/20"
                        : "border-no/30 bg-no/10 text-no hover:bg-no/20"
                  }`}
                >
                  <span className="text-sm font-semibold">{o.label}</span>
                  <span className="num text-xl font-bold">{pct(o.probability)}</span>
                </button>
              );
            })}
          </div>
        ) : (
          <div className="max-h-72 space-y-1.5 overflow-y-auto pr-0.5" role="radiogroup" aria-label="Outcome">
            {market.outcomes.map((o, i) => {
              const active = selected?.id === o.id;
              return (
                <button
                  key={o.id}
                  type="button"
                  role="radio"
                  aria-checked={active}
                  disabled={!open}
                  onClick={() => pick(o.id)}
                  className={`flex w-full items-center gap-2.5 rounded-lg border px-3 py-2 text-left text-sm transition-colors disabled:cursor-not-allowed disabled:opacity-60 ${
                    active ? "border-accent bg-accent/10" : "border-line bg-surface-2/40 hover:bg-surface-2"
                  }`}
                >
                  <span className="h-2.5 w-2.5 shrink-0 rounded-full" style={{ backgroundColor: outcomeColor(o, i) }} />
                  <span className="min-w-0 flex-1 truncate">{o.label}</span>
                  <span className="num font-semibold">{pct(o.probability)}</span>
                </button>
              );
            })}
          </div>
        )}

        <div>
          <div className="mb-2 flex items-baseline justify-between">
            <label htmlFor={sliderId} className="text-xs font-medium uppercase tracking-wide text-muted">
              Stake
            </label>
            <span className="num text-lg font-bold">
              {s} <span className="text-xs font-medium text-muted">pts</span>
            </span>
          </div>
          <input
            id={sliderId}
            type="range"
            min={1}
            max={Math.max(1, maxStake)}
            step={1}
            value={s}
            disabled={!open || noPoints}
            onChange={(e) => setStake(Number(e.target.value))}
            className="w-full cursor-pointer disabled:cursor-not-allowed"
            style={{ accentColor: color }}
          />
          <div className="mt-2 grid grid-cols-4 gap-1.5">
            {QUICK.map((q) => {
              // Capped at your points: 100 becomes "Max" when you have fewer.
              const v = Math.max(1, Math.min(q, maxStake));
              const active = s === v;
              return (
                <button
                  key={q}
                  type="button"
                  disabled={!open || noPoints || (q !== 100 && q > maxStake)}
                  onClick={() => setStake(v)}
                  className={`num rounded-md border py-1 text-xs font-semibold transition-colors disabled:cursor-not-allowed disabled:opacity-40 ${
                    active ? "border-accent bg-accent/15 text-ink" : "border-line text-muted hover:bg-surface-2 hover:text-ink"
                  }`}
                >
                  {q === 100 && maxStake < 100 ? "Max" : q}
                </button>
              );
            })}
          </div>
        </div>

        {selected && (
          <dl className="space-y-1.5 rounded-lg bg-surface-2/60 p-3 text-sm">
            <div className="flex justify-between gap-2">
              <dt className="text-muted">Current chance</dt>
              <dd className="num font-medium">{pct(selected.probability)}</dd>
            </div>
            <div className="flex justify-between gap-2">
              <dt className="text-muted">If right you earn</dt>
              <dd className="num font-semibold text-yes">≈ {compact(payout)} pts</dd>
            </div>
          </dl>
        )}

        <button
          type="button"
          onClick={submit}
          disabled={!canVote}
          className="flex w-full items-center justify-center gap-2 rounded-xl py-3 text-sm font-bold text-white transition-[filter,opacity] hover:brightness-110 disabled:cursor-not-allowed disabled:opacity-50"
          style={{ backgroundColor: color }}
        >
          {submitting && <LoaderCircle className="h-4 w-4 animate-spin" aria-hidden />}
          {!open ? "Voting closed" : noPoints ? "Out of points" : `Vote ${selected?.label ?? ""} · ${s} pts`}
        </button>

        {result && (
          <div
            role="status"
            className={`flex items-start gap-2 rounded-lg px-3 py-2 text-sm ${
              result.ok ? "bg-yes/10 text-yes" : "bg-no/10 text-no"
            }`}
          >
            {result.ok ? (
              <CircleCheck className="mt-0.5 h-4 w-4 shrink-0" aria-hidden />
            ) : (
              <CircleAlert className="mt-0.5 h-4 w-4 shrink-0" aria-hidden />
            )}
            <span>{result.text}</span>
          </div>
        )}

        <p className="text-center text-[11px] text-muted">
          Points only, no real money. Paying out ended questions isn't built yet, so points stay staked.
        </p>
      </div>
    </section>
  );
}
