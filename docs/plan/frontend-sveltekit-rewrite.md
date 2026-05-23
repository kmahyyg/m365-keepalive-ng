# Frontend Rewrite: Vanilla JS to SvelteKit

## Context

The frontend was rewritten from a vanilla JavaScript SPA (no framework, no bundler, Tailwind CSS v3 + DaisyUI v4) to a SvelteKit application using Svelte 5 (runes syntax) with Tailwind CSS v4 + DaisyUI v5. The same visual design, API integration, and build pipeline compatibility with the Go backend are preserved.

The Go backend embeds static files from `backend/static/` and serves them with SPA fallback — the SvelteKit app builds to a static SPA (no server-side rendering) via `@sveltejs/adapter-static`.

---

## Project Structure

```
frontend/
  package.json
  svelte.config.js
  vite.config.ts
  tsconfig.json
  src/
    app.html              # HTML shell
    app.css               # Tailwind v4 + DaisyUI v5 imports
    lib/
      api.ts              # fetch wrapper with 401 redirect
      auth.svelte.ts      # shared auth state (Svelte 5 runes)
      types.ts            # TypeScript interfaces for API responses
      components/
        Navbar.svelte     # navigation bar with active link state
        Alert.svelte      # reusable alert component
    routes/
      +layout.ts          # ssr: false, prerender: false
      +layout.svelte      # auth guard + navbar wrapper
      +page.svelte        # dashboard (/)
      setup/
        +page.svelte      # /setup — first-run password setup
      login/
        +page.svelte      # /login — password login
      apps/
        +page.svelte      # /apps — OAuth app CRUD
      tasks/
        +page.svelte      # /tasks — task management
      logs/
        +page.svelte      # /logs — activity log viewer
```

---

## Key Configuration

1. **svelte.config.js** — adapter-static with `fallback: 'index.html'` and output to `dist/`
2. **vite.config.ts** — `@tailwindcss/vite` plugin + dev proxy `/api` to `http://localhost:18080`
3. **No tailwind.config.js or postcss.config.js** — Tailwind v4 uses CSS-based config via `@import "tailwindcss"` and `@plugin "daisyui"` in app.css
4. **+layout.ts** — `export const ssr = false; export const prerender = false;` globally disables SSR

---

## Architecture Decisions

- **SSR disabled globally** — the app depends on cookie-based auth that only works in the browser
- **No `+page.ts` load functions** — data fetching happens in `onMount` within each page component
- **SPA fallback** via adapter-static's `fallback: 'index.html'` combined with Go backend's existing SPA fallback
- **Dev proxy** in vite.config.ts proxies `/api` to the Go backend during development
- **Svelte 5 runes** — `$state`, `$derived`, `$effect` for reactive state; `.svelte.ts` modules for shared state
- **DaisyUI v5** — inputs have borders by default (no `-bordered` suffix), `form-control` replaced with plain `<label>`

---

## Development

```bash
# Frontend dev server (with hot reload)
cd frontend && pnpm dev

# Backend (in separate terminal)
make dev-backend

# Full production build
make build

# Run the binary
./bin/m365keepalive
```

---

## Verification

1. `make build` — confirms frontend builds and Go binary compiles with embedded static files
2. `./bin/m365keepalive` — serves the SPA, all routes work on page refresh
3. Auth flow: setup -> login -> dashboard -> logout -> redirect to login
4. CRUD operations: add/test/delete OAuth app, add/run/disable/delete task
5. Logs page pagination and filtering
