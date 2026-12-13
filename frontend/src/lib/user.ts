const KEY = "versus.userId";
let cached: string | null = null;

const fresh = () => `guest-${Math.random().toString(36).slice(2, 8)}`;

/** Anonymous per-browser user id (the prototype has no auth). */
export function getUserId(): string {
  if (cached) return cached;
  try {
    const existing = localStorage.getItem(KEY);
    if (existing) return (cached = existing);
    const id = fresh();
    localStorage.setItem(KEY, id);
    return (cached = id);
  } catch {
    return (cached = fresh());
  }
}

/** Fired after a vote so the nav points chip / portfolio refetch. */
export const USER_UPDATED_EVENT = "versus:user-updated";
export const notifyUserUpdated = () => window.dispatchEvent(new Event(USER_UPDATED_EVENT));
