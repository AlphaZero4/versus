/**
 * True in the build for GitHub Pages (`npm run build:site`). That site has no server and no news:
 * the Go API runs inside the page, and votes stay in the visitor's browser.
 */
export const PUBLIC_SITE = import.meta.env.MODE === "site";
