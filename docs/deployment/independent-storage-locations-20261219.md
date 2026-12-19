# Independent storage locations acceptance

The launcher persists dataDir, clientsDir, and templatesDir independently. Settings exposes separate destinations for client files and editable templates, with a native Windows folder picker. The existing data-folder move remains available. All three move types create and verify a full-profile safety archive before shutting down the server/database, move the selected directory, verify cross-volume file copies by SHA-256, persist the updated launcher configuration and restart the application. If configuration persistence fails, the moved directory is rolled back.

GET /api/v1/storage reports all three folder paths and the database file path. POST /api/v1/data/move accepts kind (data, clients, or templates) and an absolute destination. POST /api/v1/storage/pick-folder invokes the native Windows folder picker and returns the selected path. The backup destination remains a separately configurable absolute path in Settings and is validated to remain outside application and client data roots.

Validation on KUSANAGI: go test ./..., go vet ./..., bun run typecheck, and bun test (107 passed) succeeded. The Windows desktop executable built successfully and was deployed as jobcard-v57.exe; the live /api/v1/storage endpoint returned the expected active paths. Existing data was not moved or deleted during this deployment. Cloudflare Tunnel, DNS and Access were not changed.

Remaining: add native picker controls to the main data/import/backup fields and perform interactive browser acceptance of the new picker and independent move flows before treating the UI acceptance as complete.
