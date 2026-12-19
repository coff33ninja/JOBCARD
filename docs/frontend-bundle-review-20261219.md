# Frontend bundle and lazy-loading review (2026-12-19)

## Baseline

The desktop Vite build already lazy-loaded the major views, but the shared API factory statically imported both HttpApi and MockApi plus the seed fixture. Because the selected mode was determined at runtime, the desktop build retained the unused mock implementation and sample data.

Before the change, the desktop shared factory chunk was:

- 305.34 kB raw.
- 74.85 kB gzip.

## Change

The API factory now has a compile-time HTTP-only branch for the desktop build. Vite can eliminate MockApi and the sample seed JSON from the shipped desktop bundle. The development build retains the MockApi default, and explicit HttpApi construction remains covered by factory tests.

Added tests for the MockApi development default and explicit HttpApi construction.

## Results

After the change, the desktop shared factory chunk is:

- 122.33 kB raw.
- 31.86 kB gzip.

That is a reduction of 183.01 kB raw (59.9%) and 42.99 kB gzip (57.4%) for the factory chunk. The desktop factory asset contains only a small explanatory error string mentioning MockApi; the MockApi implementation and seed payload are absent.

The build continues to split all major screens into lazy-loaded chunks. Largest route chunk is Procurement at 121.66 kB raw / 21.73 kB gzip. Main application chunk is 240.45 kB raw / 75.34 kB gzip. Desktop JS asset total is 768,156 bytes.

## Validation

- bun run typecheck passed.
- bun test passed: 106 tests, 0 failures across 20 files.
- bun run build passed for the normal development/default mode, retaining MockApi functionality.
- bun run build:desktop passed with 1,802 modules transformed.
- Go 1.27.5 built a separate candidate: C:\Temp\jobcard-v53.exe, 27,488,768 bytes, SHA-256 92670D950F566BEC84B41FE73D74E29752B132F9BD6D6852CB67A8D564D10901.
- Isolated candidate smoke on 127.0.0.1:18153 returned HTTP 200 for capabilities, clients, frontend HTML and the factory asset. The factory asset was 122,334 bytes; the integrity scan returned zero findings.
- The isolated server used temporary APPDATA, LOCALAPPDATA, Data, Clients and Templates folders and was stopped after the test. The configured v49 server and Cloudflare Tunnel were not changed.

## Scope limits

This is a measured desktop-bundle optimization, not a complete frontend performance audit. Runtime performance, slow-device profiling, route-level loading latency and Core Web Vitals remain part of broader UX acceptance.
