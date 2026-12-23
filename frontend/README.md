# HDM Frontend (Prototype)

Standalone UI prototype for HDM (Historical Data Model).

This is a pre-alpha frontend prototype. It is **not** integrated with Go core/API yet.

## Run

Open `frontend/index.html` in a browser.

Notes:
- Map tiles and Leaflet are loaded from CDN (internet access required for map view).
- Graph/timeline UI works without the map backend.

## Structure

- `index.html` — markup and script/style loading order
- `styles.css` — UI styles
- `data-adapter.js` — data boundary / demo adapter (single source of truth for UI)
- `app.config.js` — config and UI state
- `app.registry.js` — type registry (render/hit-test/info/search)
- `app.js` — UI logic, rendering, navigation

## Architecture boundary

- UI is a separate client and must not become a dependency of Domain Core / Application Layer.
- `HDMDataAdapter` is the integration point: demo data can be replaced by an HDM-backed adapter without rewriting visualization components.
- `getGraphData()` / `getMapData()` are views over the same canonical object set (shared IDs).
