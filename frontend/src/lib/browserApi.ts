/** Runs the Go API (backend/cmd/web) inside this page and answers requests the way fetch does. */

type Call = (method: string, path: string, body: string) => Promise<[status: number, body: string]>;
interface GoRuntime {
  importObject: WebAssembly.Imports;
  run(instance: WebAssembly.Instance): Promise<void>;
}

// Written by `npm run wasm`. A glob, because the local version is built without these files.
const files = import.meta.glob<string>("../wasm/*", { query: "?url", import: "default", eager: true });

async function start(): Promise<Call> {
  const load = fetch(files["../wasm/versus.wasm"]);
  await import(/* @vite-ignore */ new URL(files["../wasm/wasm_exec.js"], window.location.href).href); // defines globalThis.Go
  const g = globalThis as unknown as { Go: new () => GoRuntime; versusAPI: Call };
  const go = new g.Go();
  const res = await load;
  if (!res.ok) throw new Error(`Versus could not be loaded (${res.status})`);
  const { instance } = await WebAssembly.instantiate(await res.arrayBuffer(), go.importObject);
  void go.run(instance); // sets versusAPI before it first waits, and never ends
  return g.versusAPI;
}

let started: Promise<Call> | undefined;

export async function browserFetch(path: string, init?: RequestInit): Promise<Response> {
  started ??= start();
  let call: Call;
  try {
    call = await started;
  } catch (e) {
    started = undefined; // the next request tries again
    throw e;
  }
  const [status, body] = await call(init?.method ?? "GET", path, typeof init?.body === "string" ? init.body : "");
  return new Response(status === 204 ? null : body, { status });
}
