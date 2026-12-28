import { useEffect, useRef, useState, type FormEvent } from "react";
import { Link, NavLink, Outlet, useLocation, useNavigate } from "react-router-dom";
import { Activity, Coins, Database, LayoutGrid, Newspaper, Search, Wallet, TrendingUp, type LucideIcon } from "lucide-react";
import { api } from "../lib/api";
import { compact } from "../lib/format";
import type { User } from "../lib/types";
import { getUserId, USER_UPDATED_EVENT } from "../lib/user";
import LiveTicker from "./LiveTicker";
import { PUBLIC_SITE } from "../lib/site";

const NAV: { to: string; label: string; icon: LucideIcon; end?: boolean }[] = [
  { to: "/", label: "Markets", icon: LayoutGrid, end: true },
  { to: "/explore", label: "News", icon: Newspaper },
  { to: "/trends", label: "Trends", icon: TrendingUp },
  { to: "/signals", label: "Signals", icon: Activity },
  { to: "/sources", label: "Sources", icon: Database },
  { to: "/portfolio", label: "Portfolio", icon: Wallet },
].filter(({ to }) => !PUBLIC_SITE || (to !== "/explore" && to !== "/sources"));

const navClass = ({ isActive }: { isActive: boolean }) =>
  `inline-flex shrink-0 items-center gap-1.5 rounded-lg px-3 py-1.5 text-sm font-medium transition-colors ${
    isActive ? "bg-surface-2 text-ink" : "text-muted hover:bg-surface hover:text-ink"
  }`;

function NavItems() {
  return (
    <>
      {NAV.map(({ to, label, icon: Icon, end }) => (
        <NavLink key={to} to={to} end={end} className={navClass}>
          <Icon className="h-4 w-4" aria-hidden />
          {label}
        </NavLink>
      ))}
    </>
  );
}

export default function Layout() {
  const navigate = useNavigate();
  const location = useLocation();
  const inputRef = useRef<HTMLInputElement>(null);
  const [q, setQ] = useState("");
  const [user, setUser] = useState<User | null>(null);
  const [demo, setDemo] = useState(false);

  // Asked on every page change, and again until it answers: made-up odds must not show without the banner.
  useEffect(() => {
    let alive = true;
    let timer = 0;
    const ask = () => {
      api
        .health()
        .then((h) => alive && setDemo(h.demo))
        .catch(() => {
          if (alive) timer = window.setTimeout(ask, 3000);
        });
    };
    ask();
    return () => {
      alive = false;
      window.clearTimeout(timer);
    };
  }, [location.pathname]);

  // Keep the box in sync with /search?q=…
  useEffect(() => {
    if (location.pathname === "/search") setQ(new URLSearchParams(location.search).get("q") ?? "");
  }, [location.pathname, location.search]);

  // Scroll to top on page change.
  useEffect(() => {
    window.scrollTo(0, 0);
  }, [location.pathname]);

  // "/" or ⌘K / Ctrl+K focuses search.
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const el = e.target as HTMLElement | null;
      const typing =
        !!el && (el.tagName === "INPUT" || el.tagName === "TEXTAREA" || el.tagName === "SELECT" || el.isContentEditable);
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
        e.preventDefault();
        inputRef.current?.focus();
        inputRef.current?.select();
      } else if (e.key === "/" && !typing) {
        e.preventDefault();
        inputRef.current?.focus();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  // Points chip.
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

  const onSubmit = (e: FormEvent) => {
    e.preventDefault();
    const v = q.trim();
    if (!v) return;
    navigate(`/search?q=${encodeURIComponent(v)}`);
    inputRef.current?.blur();
  };

  return (
    <div className="flex min-h-screen flex-col overflow-x-clip">
      <header className="sticky top-0 z-40 border-b border-line bg-bg/75 backdrop-blur-xl">
        <div className="mx-auto flex h-14 max-w-7xl items-center gap-3 px-4">
          <Link to="/" className="flex shrink-0 items-center gap-2" aria-label="Versus home">
            <span className="grid h-8 w-8 place-items-center rounded-lg bg-accent text-[13px] font-black tracking-tighter text-white shadow-lg shadow-accent/30">
              VS
            </span>
            <span className="text-lg font-bold tracking-tight">Versus</span>
          </Link>

          <form onSubmit={onSubmit} role="search" className="relative min-w-0 flex-1 lg:max-w-md">
            <Search
              className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-muted"
              aria-hidden
            />
            <input
              ref={inputRef}
              type="text"
              enterKeyHint="search"
              value={q}
              onChange={(e) => setQ(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === "Escape") e.currentTarget.blur();
              }}
              placeholder={PUBLIC_SITE ? "Search markets" : "Search markets and news"}
              aria-label="Search"
              className="peer h-9 w-full rounded-lg border border-line bg-surface pl-9 pr-9 text-sm text-ink outline-none transition placeholder:text-muted/70 focus:border-accent/60 focus:bg-surface-2 focus:ring-2 focus:ring-accent/20"
            />
            <kbd className="pointer-events-none absolute right-2 top-1/2 hidden -translate-y-1/2 rounded border border-line px-1.5 font-sans text-[10px] text-muted sm:block peer-focus:hidden">
              /
            </kbd>
          </form>

          <nav className="ml-auto hidden items-center gap-1 lg:flex" aria-label="Main">
            <NavItems />
          </nav>

          <Link
            to="/portfolio"
            className="flex h-9 shrink-0 items-center gap-1.5 rounded-lg border border-line bg-surface px-2.5 text-sm font-semibold transition-colors hover:border-accent/50 lg:ml-0"
            title={user ? `${user.displayName} · ${user.points} points` : "Your points"}
          >
            <Coins className="h-4 w-4 text-warn" aria-hidden />
            <span className="num">{user ? compact(user.points) : "—"}</span>
            <span className="hidden text-xs font-normal text-muted sm:inline">pts</span>
          </Link>
        </div>

        <nav
          className="mx-auto flex max-w-7xl gap-1 overflow-x-auto px-4 pb-2 [scrollbar-width:none] lg:hidden [&::-webkit-scrollbar]:hidden"
          aria-label="Main"
        >
          <NavItems />
        </nav>
      </header>

      {demo && (
        <p className="border-b border-warn/30 bg-warn/10 px-4 py-1.5 text-center text-xs text-warn">
          Demo mode: the votes, odds and sample headlines are made up, and your votes are not saved.
        </p>
      )}
      {PUBLIC_SITE && (
        <p className="border-b border-line bg-surface px-4 py-1.5 text-center text-xs text-muted">
          Your votes stay in this browser and are not shared, so the odds show only your own votes.
        </p>
      )}
      <LiveTicker />

      <main className="mx-auto w-full max-w-7xl flex-1 px-4 py-6">
        <Outlet />
      </main>

      <footer className="border-t border-line">
        <div className="mx-auto flex max-w-7xl items-center gap-2 px-4 py-6 text-xs text-muted">
          <span className="grid h-5 w-5 place-items-center rounded bg-accent/20 text-[9px] font-black text-accent">VS</span>
          Versus prototype · crowd odds are not financial advice
        </div>
      </footer>
    </div>
  );
}
