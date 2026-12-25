# gaespagram API docs

Reference site for the high-level `telegram.Client` API. The deployed site is at https://gaespagram-api-docs.comharp.workers.dev.

## Setup

```sh
bun install
bun run dev
```

Vite serves the site at `http://127.0.0.1:5173`. Build and preview it with:

```sh
bun run build
bun run preview
```

The catalog is generated from the high-level methods in the parent `telegram` package. The site is a static React/Vite app and does not call Telegram. To deploy the built site with an authenticated Cloudflare CLI:

```sh
bun run build
cf deploy ./dist
```
