import { useEffect, useMemo, useState, type ReactNode } from "react";
import { Link } from "react-router-dom";
import { ArrowRight, Coins, Crown, Target, Trophy, Vote as VoteIcon } from "lucide-react";
import { api } from "../lib/api";
import type { User, VoteWithMarket } from "../lib/types";
import { compact, pct, plural, signed, timeAgo } from "../lib/format";
import { PUBLIC_SITE } from "../lib/site";
import { getUserId, USER_UPDATED_EVENT } from "../lib/user";

const errMsg = (e: unknown) => (e instanceof Error ? e.message : String(e));

const initials = (name: string) =>
  name
    .split(/[\s_-]+/)
    .filter(Boolean)
    .slice(0, 2)
    .map((w) => w.charAt(0).toUpperCase())
    .join("") || "?";

export default function Portfolio() {
  const userId = getUserId();
  const [user, setUser] = useState<User | null>(null);
  const [userError, setUserError] = useState<string | null>(null);
  const [votes, setVotes] = useState<VoteWithMarket[] | null>(null);
  const [leaders, setLeaders] = useState<User[] | null>(null);
  const [tick, setTick] = useState(0);

  // refetch whenever a vote happens anywhere in the app
  useEffect(() => {
    const onUpdate = () => setTick((t) => t + 1);
    window.addEventListener(USER_UPDATED_EVENT, onUpdate);
    return () => window.removeEventListener(USER_UPDATED_EVENT, onUpdate);
  }, []);

  useEffect(() => {
    let cancelled = false;
    Promise.allSettled([api.user(userId), api.userVotes(userId), api.leaderboard()]).then(([u, v, l]) => {
      if (cancelled) return;
      if (u.status === "fulfilled") {
        setUser(u.value);
        setUserError(null);
      } else {
        setUserError(errMsg(u.reason));
      }
      setVotes(v.status === "fulfilled" ? v.value : (prev) => prev ?? []);
      setLeaders(l.status === "fulfilled" ? l.value : (prev) => prev ?? []);
    });
    return () => {
      cancelled = true;
    };
  }, [userId, tick]);

  const sortedVotes = useMemo(
    () => [...(votes ?? [])].sort((a, b) => new Date(b.createdAt).getTime() - new Date(a.createdAt).getTime()),
    [votes],
  );

  const rank = leaders ? leaders.findIndex((u) => u.id === userId) + 1 : 0;
  const staked = sortedVotes.filter((v) => v.market.status === "open").reduce((s, v) => s + v.stake, 0);
  const avgMove = sortedVotes.length
    ? (sortedVotes.reduce((s, v) => s + (v.currentProbability - v.probabilityAtVote), 0) / sortedVotes.length) * 100
    : 0;
  const displayName = user?.displayName || userId;

  return (
    <div className="grid w-full min-w-0 gap-6 lg:grid-cols-3">
      <div className="flex min-w-0 flex-col gap-6 lg:col-span-2">
        {/* user card */}
        <section className="card relative overflow-hidden p-5">
          <div
            className="pointer-events-none absolute -right-16 -top-16 h-48 w-48 rounded-full bg-accent/15 blur-3xl"
            aria-hidden="true"
          />
          <div className="relative flex items-center gap-4">
            <div className="flex h-14 w-14 shrink-0 items-center justify-center rounded-2xl bg-gradient-to-br from-accent to-accent/40 text-lg font-bold text-white">
              {initials(displayName)}
            </div>
            <div className="min-w-0">
              <h1 className="truncate text-xl font-bold sm:text-2xl">{displayName}</h1>
              <div className="flex flex-wrap items-center gap-x-2 text-xs text-muted">
                <span className="font-mono">{userId}</span>
                {rank > 0 && !PUBLIC_SITE && (
                  <>
                    <span aria-hidden="true">·</span>
                    <span className="text-warn">Rank #{rank}</span>
                  </>
                )}
              </div>
            </div>
          </div>
          {userError && !user && (
            <p className="relative mt-3 text-xs text-muted">
              Profile not available yet ({userError}) — cast your first vote to get started.
            </p>
          )}
          <div className="relative mt-5 grid grid-cols-2 gap-3 sm:grid-cols-4">
            <UserStat icon={<Coins size={14} />} label="Points" value={user ? compact(user.points) : "—"} accent="text-warn" />
            <UserStat icon={<VoteIcon size={14} />} label="Votes" value={user ? String(user.votesCount) : "—"} />
            <UserStat
              icon={<Target size={14} />}
              label="Accuracy"
              value={user?.accuracy ? pct(user.accuracy) : "—"}
              hint={user?.accuracy ? undefined : "no settled questions"}
              accent="text-yes"
            />
            <UserStat
              icon={<Trophy size={14} />}
              label="At stake"
              value={votes ? compact(staked) : "—"}
              hint={sortedVotes.length ? `odds moved ${signed(avgMove)}pp` : undefined}
            />
          </div>
        </section>

        {/* votes */}
        <section className="card min-w-0 overflow-hidden">
          <div className="flex items-center justify-between gap-3 border-b border-line px-4 py-3">
            <h2 className="font-semibold">Your votes</h2>
            {sortedVotes.length > 0 && <span className="num text-xs text-muted">{sortedVotes.length} {plural(sortedVotes.length, "position")}</span>}
          </div>
          {votes === null ? (
            <div className="flex flex-col gap-2 p-4" aria-hidden="true">
              {Array.from({ length: 4 }, (_, i) => (
                <div key={i} className="h-10 animate-pulse rounded-lg bg-surface-2/70" />
              ))}
            </div>
          ) : sortedVotes.length === 0 ? (
            <div className="flex flex-col items-center gap-3 px-6 py-12 text-center">
              <div className="flex h-12 w-12 items-center justify-center rounded-full bg-accent/15 text-accent">
                <VoteIcon size={22} aria-hidden="true" />
              </div>
              <div>
                <p className="font-semibold">No votes yet</p>
                <p className="mt-1 text-sm text-muted">
                  Back your calls with points — your positions show up here.
                </p>
              </div>
              <Link
                to="/"
                className="inline-flex items-center gap-1.5 rounded-lg bg-accent px-4 py-2 text-sm font-semibold text-white hover:bg-accent/85"
              >
                Browse markets <ArrowRight size={15} aria-hidden="true" />
              </Link>
            </div>
          ) : (
            <div className="overflow-x-auto">
              <table className="w-full min-w-[680px] border-collapse text-sm">
                <thead>
                  <tr className="border-b border-line bg-surface-2/60 text-left text-[11px] uppercase tracking-wider text-muted">
                    <th className="px-4 py-2.5 font-medium">Market</th>
                    <th className="px-3 py-2.5 font-medium">Outcome</th>
                    <th className="px-3 py-2.5 text-right font-medium">Stake</th>
                    <th className="px-3 py-2.5 text-right font-medium">Odds then → now</th>
                    <th className="px-3 py-2.5 text-right font-medium">Δ</th>
                    <th className="px-4 py-2.5 text-right font-medium">When</th>
                  </tr>
                </thead>
                <tbody>
                  {sortedVotes.map((v) => {
                    const delta = (v.currentProbability - v.probabilityAtVote) * 100;
                    const resolved = v.market.status === "resolved" && !!v.market.resolvedOutcomeId;
                    const won = resolved && v.market.resolvedOutcomeId === v.outcomeId;
                    return (
                      <tr key={v.id} className="border-b border-line/60 last:border-0 hover:bg-surface-2/40">
                        <td className="max-w-[320px] px-4 py-2.5">
                          <Link
                            to={`/market/${encodeURIComponent(v.marketId)}`}
                            className="flex min-w-0 items-center gap-2 font-medium text-ink hover:text-accent"
                            title={v.market.question}
                          >
                            <span className="shrink-0 text-base" aria-hidden="true">
                              {v.market.icon}
                            </span>
                            <span className="truncate">{v.market.question}</span>
                          </Link>
                        </td>
                        <td className="px-3 py-2.5">
                          <div className="flex items-center gap-1.5">
                            <span
                              className={`whitespace-nowrap rounded-md px-1.5 py-0.5 text-xs font-semibold ${
                                v.outcomeId === "yes"
                                  ? "bg-yes/15 text-yes"
                                  : v.outcomeId === "no"
                                    ? "bg-no/15 text-no"
                                    : "bg-surface-2 text-ink"
                              }`}
                            >
                              {v.outcomeLabel}
                            </span>
                            {resolved && (
                              <span
                                className={`rounded px-1 text-[10px] font-bold uppercase ${
                                  won ? "bg-yes/20 text-yes" : "bg-no/20 text-no"
                                }`}
                              >
                                {won ? "Won" : "Lost"}
                              </span>
                            )}
                          </div>
                        </td>
                        <td className="num px-3 py-2.5 text-right">{v.stake}</td>
                        <td className="num whitespace-nowrap px-3 py-2.5 text-right text-muted">
                          {pct(v.probabilityAtVote)} <span aria-hidden="true">→</span>{" "}
                          <span className="font-semibold text-ink">{pct(v.currentProbability)}</span>
                        </td>
                        <td
                          className={`num px-3 py-2.5 text-right font-semibold ${
                            delta > 0.05 ? "text-yes" : delta < -0.05 ? "text-no" : "text-muted"
                          }`}
                        >
                          {signed(delta)}pp
                        </td>
                        <td className="whitespace-nowrap px-4 py-2.5 text-right text-xs text-muted">
                          {timeAgo(v.createdAt)}
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
          )}
        </section>
      </div>

      {/* leaderboard: the public site only knows this visitor */}
      <aside hidden={PUBLIC_SITE} className="card h-fit min-w-0 overflow-hidden">
        <div className="flex items-center gap-2 border-b border-line px-4 py-3">
          <Crown size={16} className="text-warn" aria-hidden="true" />
          <h2 className="font-semibold">Leaderboard</h2>
        </div>
        {leaders === null ? (
          <div className="flex flex-col gap-2 p-4" aria-hidden="true">
            {Array.from({ length: 6 }, (_, i) => (
              <div key={i} className="h-8 animate-pulse rounded-lg bg-surface-2/70" />
            ))}
          </div>
        ) : leaders.length === 0 ? (
          <p className="p-6 text-center text-sm text-muted">No forecasters yet.</p>
        ) : (
          <table className="w-full border-collapse text-sm">
            <thead>
              <tr className="text-left text-[11px] uppercase tracking-wider text-muted">
                <th className="w-12 px-4 py-2 font-medium">#</th>
                <th className="px-2 py-2 font-medium">Name</th>
                <th className="px-2 py-2 text-right font-medium">Points</th>
                <th className="px-4 py-2 text-right font-medium">Acc.</th>
              </tr>
            </thead>
            <tbody>
              {leaders.map((u, i) => {
                const me = u.id === userId;
                return (
                  <tr
                    key={u.id}
                    className={`border-t border-line/60 ${me ? "bg-accent/10" : "hover:bg-surface-2/40"}`}
                    aria-current={me ? "true" : undefined}
                  >
                    <td className="px-4 py-2">
                      <RankBadge rank={i + 1} />
                    </td>
                    <td className="max-w-0 px-2 py-2">
                      <div className="flex min-w-0 items-center gap-1.5">
                        <span className={`truncate ${me ? "font-semibold text-accent" : "text-ink"}`}>
                          {u.displayName || u.id}
                        </span>
                        {me && (
                          <span className="shrink-0 rounded bg-accent px-1 text-[10px] font-bold uppercase text-white">
                            You
                          </span>
                        )}
                      </div>
                    </td>
                    <td className="num px-2 py-2 text-right font-medium">{compact(u.points)}</td>
                    <td className="num px-4 py-2 text-right text-muted">
                      {u.accuracy ? pct(u.accuracy) : "—"}
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        )}
        {leaders !== null && leaders.length > 0 && rank === 0 && (
          <p className="border-t border-line px-4 py-3 text-xs text-muted">
            You're not ranked yet — vote on a few markets to climb the board.
          </p>
        )}
      </aside>
    </div>
  );
}

function UserStat({
  icon,
  label,
  value,
  accent,
  hint,
}: {
  icon: ReactNode;
  label: string;
  value: string;
  accent?: string;
  hint?: string;
}) {
  return (
    <div className="min-w-0 rounded-xl border border-line bg-bg/60 px-3 py-2.5">
      <div className="flex items-center gap-1.5 text-[11px] font-medium uppercase tracking-wider text-muted">
        <span className={accent ?? "text-muted"} aria-hidden="true">
          {icon}
        </span>
        {label}
      </div>
      <div className={`num mt-0.5 text-xl font-semibold ${accent ?? "text-ink"}`}>{value}</div>
      {hint && <div className="num truncate text-[11px] text-muted">{hint}</div>}
    </div>
  );
}

function RankBadge({ rank }: { rank: number }) {
  const medal =
    rank === 1
      ? "bg-warn/20 text-warn ring-warn/40"
      : rank === 2
        ? "bg-ink/15 text-ink ring-ink/30"
        : rank === 3
          ? "bg-[#cd7f32]/20 text-[#e3a56b] ring-[#cd7f32]/40"
          : "text-muted ring-transparent";
  return (
    <span
      className={`num inline-flex h-6 w-6 items-center justify-center rounded-full text-xs font-bold ring-1 ring-inset ${medal}`}
    >
      {rank}
    </span>
  );
}
