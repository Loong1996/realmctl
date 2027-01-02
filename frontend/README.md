# HopAxis React frontend

The controller serves the admin console at `/admin`, the customer portal at `/` and `/portal`, and independent checkout, public status, metrics, home and bot sign-in pages. Each view is a React tree. The browser uses same-origin ES modules. There is no runtime CDN, Node.js process or second HTTP server.

## Build

Use a supported Node.js 22 or newer with npm. From the repository root run `make panel` to install the locked dependencies and rebuild, or `make panel-check` to check for stale output. For repeated edits, run the following commands in this directory.

```sh
npm ci --ignore-scripts --no-fund --no-audit
npm run build
npm run check
```

Edit `src/*.jsx` for React views and `src/*.js` for data logic, integrations and dictionaries. The build provides the React namespace for JSX files. Use `React.useState`, `React.useEffect` and other hooks inside function components. Run `npm run format` before committing source changes.

- `openwrt.jsx` is the optional OpenWrt LuCI view. Its separate IPK contains the complete browser runtime. Keep the LuCI module preamble, native UCI map and secure request checks intact. The browser test extracts the IPK and replays its exact POST data against the bundled ucode handler.
- `index.html` is the admin document template. The build pre-renders `AdminLogin` as inert markup so an anonymous sign-in does not load the authenticated console graph. The same component renders on logout.
- `src/theme-start.js` runs before stylesheets. It starts the public theme request and manages the initial loading screen. The build embeds the trusted local `swallow-flight.svg` directly. Keep the first and last contours identical to the product mark. Each entry view clears its own loading state when ready or when presenting an error. Background refreshes leave the loading screen off.
- `renderer.js` initializes the shared React DOM client for page entry points. The anonymous shell can request it on demand for the appearance picker. `react-root.js` manages the synchronous boundaries used by existing form actions and independently refreshed regions. Reconcile background snapshots with `renderRegion`. Use `mountRegion` to start a new draft and `emptyRegion` to dispose of a mounted region.
- `console.jsx` owns navigation, page lifetimes, live updates and the application view. A dialog stack keeps a separate mounted form per level so that the Back action preserves drafts, file selections and scroll positions.
- `portal.jsx` manages the signed-in customer session. Checkout and public pages own their own data requests. Discard responses that belong to a previous session or unmounted screen.
- `settings-hub.jsx` lists the settings categories and shared business commands. `settings-editor.jsx` reads controller schemas and submits one explicitly authorized change at a time. A stored secret is represented only by a presence flag.
- Use React children for text and mark business values with `data-i18n-skip`. Localize interface labels only. User-supplied text and API responses must never be parsed as executable markup.

The build keeps sign-in dependencies and the public entry modules separate, then splits shared code into content-addressed `view-*.js` files. The JS modules and admin document in `internal/dashboard` are generated, checked in, and embedded by Go and the mobile build. Commit them with their sources. CSS, illustrations and other static shell documents remain in `internal/dashboard`. Browser builds use the same CSP and asset paths on every platform. The handbook and isolated third-party consent frames have separate trust and packaging boundaries.

## Check the result

Run from the repository root with Go, Python Playwright, Chromium and WebKit installed.

```sh
make build
python3 -B scripts/openwrt_test.py
python3 -B scripts/test_console_start.py --binary bin/hopaxis --browser both
python3 -B scripts/test_console_settings.py --binary bin/hopaxis --browser both
sh scripts/test_console.sh bin/hopaxis
```

The test controllers use temporary data and loopback listeners. The mobile packaging tests also check the embedded module manifest and UI fingerprint.
