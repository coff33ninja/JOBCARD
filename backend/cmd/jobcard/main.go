// Command jobcard runs the JobCard backend: HTTP API on localhost, SQLite storage in the user profile.
package main

import (
	"context"
	"embed"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/getlantern/systray"

	"jobcard/internal/api"
	"jobcard/internal/backup"
	"jobcard/internal/core"
	"jobcard/internal/domain"
	"jobcard/internal/export"
	"jobcard/internal/mcp"
)

const version = "0.1.0"

//go:embed dist
var bundledUI embed.FS

func main() {
	var (
		addr             = flag.String("addr", "127.0.0.1:8080", "listen address (non-loopback requires a bearer token and TLS)")
		dataDir          = flag.String("data-dir", "", "override the remembered data folder")
		clientsDir       = flag.String("clients-dir", "", "override the remembered client files folder")
		templatesDir     = flag.String("templates-dir", "", "override the remembered editable templates folder")
		mcpMode          = flag.Bool("mcp", false, "run as an MCP server on stdin/stdout instead of the HTTP API (for Claude Desktop)")
		seedPath         = flag.String("seed", "", "DEVELOPMENT ONLY: load sample data from this seed.json into an empty database")
		importServices   = flag.String("import-services", "", "import or update the service catalogue from this JSON file, then exit")
		backupPath       = flag.String("backup", "", "create a backup archive at this path, then exit")
		verifyBackupPath = flag.String("verify-backup", "", "verify a backup archive, then exit")
		restorePath      = flag.String("restore", "", "restore a verified backup into a new directory, then exit")
		restoreTo        = flag.String("restore-to", "", "new, unused parent directory for --restore")
		checkIntegrity   = flag.Bool("check-integrity", false, "scan database relationships and foreign keys, then exit")
		todayFlag        = flag.String("today", "", "override today's date (YYYY-MM-DD) for testing")
		static           = flag.String("static", "", "override the embedded UI with a folder on disk (development only)")
		showTray         = flag.Bool("tray", runtime.GOOS == "windows", "show a tray icon with Open and Exit actions on supported platforms")
		openBrowser      = flag.Bool("open", true, "open the frontend in the default browser after startup")
		token            = flag.String("token", "", "require this bearer token on every API request (or set JOBCARD_TOKEN)")
		tlsCert          = flag.String("tls-cert", "", "TLS certificate PEM file (required for non-loopback listeners)")
		tlsKey           = flag.String("tls-key", "", "TLS private key PEM file (required for non-loopback listeners)")
		apiOnly          = flag.Bool("api-only", false, "disable the browser UI; required for non-loopback API access")
		trustedHostsFlag = flag.String("trusted-hosts", "", "comma-separated exact hostnames accepted behind a trusted reverse proxy on a loopback listener")
	)
	flag.Parse()
	if *restorePath != "" && *restoreTo == "" {
		fatalStartup("--restore requires --restore-to with a new, unused directory")
	}
	if *restorePath == "" && *restoreTo != "" {
		fatalStartup("--restore-to can only be used with --restore")
	}
	if *restorePath != "" && (*backupPath != "" || *verifyBackupPath != "" || *checkIntegrity || *seedPath != "" || *importServices != "" || *mcpMode) {
		fatalStartup("--restore cannot be combined with other maintenance modes")
	}
	if *backupPath != "" && (*checkIntegrity || *seedPath != "" || *importServices != "" || *mcpMode) {
		fatalStartup("--backup cannot be combined with --seed, --import-services, or --mcp")
	}
	if *checkIntegrity && (*backupPath != "" || *verifyBackupPath != "" || *seedPath != "" || *importServices != "" || *mcpMode) {
		fatalStartup("--check-integrity cannot be combined with other maintenance modes")
	}
	if *backupPath != "" && *verifyBackupPath != "" {
		fatalStartup("Use either --backup or --verify-backup, not both")
	}
	if *restorePath != "" {
		result, err := backup.Restore(context.Background(), *restorePath, *restoreTo)
		if err != nil {
			fatalStartupError("backup_restore_failed", "Backup restore failed. Check the selected archive and destination, then review jobcard.log.", err)
		}
		fmt.Printf("Backup restored and verified in %s\n", result.Destination)
		fmt.Println("Restored folders:")
		fmt.Println("  data: " + result.DataDir)
		fmt.Println("  clients: " + result.ClientsDir)
		fmt.Println("  templates: " + result.TemplatesDir)
		return
	}
	if *verifyBackupPath != "" {
		manifest, err := backup.Verify(context.Background(), *verifyBackupPath)
		if err != nil {
			fatalStartupError("backup_verification_failed", "Backup verification failed. Check the selected archive and review jobcard.log.", err)
		}
		fmt.Printf("Backup verified: %d entries, created %s, database %s\n", len(manifest.Entries), manifest.CreatedAt.Format(time.RFC3339), manifest.Root.DatabasePath)
		return
	}

	configRoot, err := os.UserConfigDir()
	if err != nil {
		fatalStartupError("config_directory_unavailable", "Cannot find the user configuration directory.", err)
	}
	configPath := appConfigFile(configRoot)
	if err := ensurePrivateDirectory(filepath.Dir(configPath)); err != nil {
		fatalStartupError("config_directory_create_failed", "Cannot create the application settings directory.", err)
	}
	logFile, err := os.OpenFile(filepath.Join(filepath.Dir(configPath), "jobcard.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		fatalStartupError("log_file_open_failed", "Cannot open the application log file.", err)
	}
	if err := logFile.Chmod(0o600); err != nil {
		fatalStartupError("log_file_permissions_failed", "Cannot secure the application log file.", err)
	}
	log.SetOutput(logFile)
	defer logFile.Close()

	config, err := loadAppConfig(configPath, defaultAppConfig(configRoot))
	if err != nil {
		fatalStartupError("config_load_failed", "Cannot load JobCard settings.", err)
	}
	config = applyFolderOverrides(config, *dataDir, *clientsDir, *templatesDir)
	*dataDir, *clientsDir, *templatesDir = config.DataDir, config.ClientsDir, config.TemplatesDir
	if *checkIntegrity {
		if _, err := os.Stat(filepath.Join(*dataDir, "jobcard.sqlite")); err != nil {
			fatalStartupError("integrity_database_missing", "Integrity scan requires an existing database.", err)
		}
	}

	today := func() string { return time.Now().Format("2006-01-02") }
	if *todayFlag != "" {
		if !domain.ValidDate(*todayFlag) {
			fatalStartup("--today must be YYYY-MM-DD")
		}
		fixed := *todayFlag
		today = func() string { return fixed }
	}

	if err := core.EnsurePrivateDir(*clientsDir); err != nil {
		fatalStartupError("client_folder_prepare_failed", "Cannot prepare the client files folder.", err)
	}
	svc, err := core.NewService(*dataDir, *clientsDir, today)
	if err != nil {
		if strings.Contains(err.Error(), "newer than this application supports") {
			log.Printf("event=database_schema_ahead detail=%q", err.Error())
			fatalStartup("This database was upgraded by a newer JobCard version. Update JobCard before opening it. Do not delete, reset, recreate or replace the database; this version has not changed its data.")
		}
		fatalStartupError("database_open_failed", "Cannot open the JobCard database. Its data has not been reset. Use a verified backup before attempting recovery.", err)
	}
	defer svc.Close()
	if settings, settingsErr := svc.GetSettings(); settingsErr == nil && settings.BackupDirectory == "" {
		settings.BackupDirectory = filepath.Join(filepath.Dir(configPath), "Backups")
		if _, saveErr := svc.UpdateSettings(settings); saveErr != nil {
			log.Printf("event=default_backup_directory_not_configured error_type=%T", saveErr)
		}
	}
	if *checkIntegrity {
		report, err := svc.InspectIntegrity()
		if err != nil {
			fatalStartupError("integrity_scan_failed", "The database integrity scan could not complete.", err)
		}
		fmt.Println("Integrity scan complete:", len(report.Findings), "finding(s)")
		for _, finding := range report.Findings {
			fmt.Println(finding.Code, "|", finding.Table, "|", finding.RecordID, "|", finding.Detail)
		}
		if len(report.Findings) > 0 {
			_ = svc.Close()
			os.Exit(2)
		}
		return
	}

	tpls := export.Templates{Dir: *templatesDir}
	if created, err := tpls.Ensure(); err != nil {
		fatalStartupError("templates_prepare_failed", "Cannot prepare the Word templates folder.", err)
	} else if len(created) > 0 {
		log.Printf("event=default_templates_created count=%d", len(created))
	}

	if *backupPath != "" {
		manifest, err := backup.Create(context.Background(), backup.Options{DB: svc.DB, DatabasePath: svc.DBPath, DataDir: svc.DataDir, ClientsDir: svc.ClientsDir, TemplatesDir: *templatesDir, OutputPath: *backupPath})
		if err != nil {
			fatalStartupError("backup_create_failed", "Backup could not be completed. Review jobcard.log and available disk space.", err)
		}
		fmt.Printf("Backup created: %s (%d entries)\n", *backupPath, len(manifest.Entries))
		return
	}

	if *seedPath != "" {
		seeded, err := svc.Seed(*seedPath)
		if err != nil {
			logFailure("sample_data_seed_failed", err)
			os.Exit(1)
		}
		if seeded {
			log.Printf("event=sample_data_seeded")
		} else {
			log.Printf("event=sample_data_seed_skipped reason=database_not_empty")
		}
	}

	if *importServices != "" {
		res, err := svc.ImportServiceCatalogue(*importServices)
		if err != nil {
			logFailure("service_catalogue_import_failed", err)
			os.Exit(1)
		}
		log.Printf("event=service_catalogue_imported inserted=%d updated=%d unchanged=%d deactivated=%d price_changes=%d", res.Inserted, res.Updated, res.Unchanged, res.Deactivated, res.PriceChanges)
		fmt.Printf("service catalogue: inserted=%d updated=%d unchanged=%d deactivated=%d priceChanges=%d\n",
			res.Inserted, res.Updated, res.Unchanged, res.Deactivated, res.PriceChanges)
		return
	}

	if *mcpMode {
		log.Printf("event=mcp_server_started transport=stdio")
		srv := &mcp.Server{Svc: svc, Templates: tpls, Version: version}
		if err := srv.Serve(os.Stdin, os.Stdout); err != nil {
			logFailure("mcp_server_failed", err)
			os.Exit(1)
		}
		return
	}
	if *token == "" {
		*token = os.Getenv("JOBCARD_TOKEN")
	}
	loopback := api.IsLoopbackAddr(*addr)
	var trustedHosts []string
	for _, host := range strings.Split(*trustedHostsFlag, ",") {
		if host = strings.TrimSpace(host); host != "" {
			trustedHosts = append(trustedHosts, host)
		}
	}
	if len(trustedHosts) > 0 && !loopback {
		fatalStartup("--trusted-hosts can only be used with a loopback listener")
	}
	tlsEnabled := *tlsCert != "" || *tlsKey != ""
	if err := validateNetworkConfig(*addr, *token, *tlsCert, *tlsKey, *apiOnly); err != nil {
		fatalStartup(err.Error())
	}
	if !loopback && *token == "" {
		fatalStartup(fmt.Sprintf("Refusing to listen on %s without authentication. Set --token/JOBCARD_TOKEN.", *addr))
	}
	if !loopback && !tlsEnabled {
		fatalStartup(fmt.Sprintf("Refusing to expose JobCard over plain HTTP on %s. Supply --tls-cert and --tls-key, or bind to localhost and use a TLS reverse proxy.", *addr))
	}
	if *static == "" && !*apiOnly {
		if extracted, err := extractBundledUI(); err == nil {
			*static = extracted
			log.Printf("event=embedded_frontend_extracted")
		} else {
			*static = findStaticDir()
			if *static == "" && !*apiOnly {
				logFailure("embedded_frontend_extract_failed", err)
			}
		}
	}
	uiURL := appURL(*addr, tlsEnabled)
	backupManager, err := backup.NewManager(func() (backup.Options, backup.Schedule, error) {
		settings, err := svc.GetSettings()
		if err != nil {
			return backup.Options{}, backup.Schedule{}, err
		}
		return backup.Options{
			DB: svc.DB, DatabasePath: svc.DBPath, DataDir: svc.DataDir,
			ClientsDir: svc.ClientsDir, TemplatesDir: *templatesDir,
		}, backup.Schedule{
			Enabled: settings.BackupEnabled, Directory: settings.BackupDirectory,
			IntervalDays: settings.BackupIntervalDays, RetentionCount: settings.BackupRetentionCount,
		}, nil
	}, filepath.Join(filepath.Dir(configPath), "backup-status.json"))
	if err != nil {
		fatalStartup("Cannot initialize backup status.")
	}
	backupCtx, backupCancel := context.WithCancel(context.Background())
	backupManager.Start(backupCtx)
	defer func() {
		backupCancel()
		backupManager.Wait()
	}()

	apiServer := &api.Server{Svc: svc, Backup: backupManager, Templates: tpls, Static: *static, Loopback: loopback, TrustedHosts: trustedHosts, Token: *token}
	apiServer.PickFolder = selectFolder
	srv := &http.Server{Addr: *addr, Handler: apiServer.Handler(), ReadHeaderTimeout: 10 * time.Second}
	apiServer.ActivateProfile = func(destination string) {
		go func() {
			time.Sleep(700 * time.Millisecond)
			restartAfterAction(trayAction{kind: "profile", path: destination}, config, configPath, srv, svc)
		}()
	}
	apiServer.MoveData = func(kind, destination string) {
		go func() {
			time.Sleep(700 * time.Millisecond)
			restartAfterAction(trayAction{kind: kind, path: destination}, config, configPath, srv, svc)
		}()
	}
	log.Printf("event=http_server_starting listen_addr=%q tls=%t loopback=%t", *addr, tlsEnabled, loopback)
	if *static != "" {
		log.Printf("event=frontend_served url=%q", uiURL)
	} else {
		log.Printf("event=frontend_not_configured")
	}

	listener, err := net.Listen("tcp", srv.Addr)
	if err != nil {
		fatalStartupError("http_listener_start_failed", "Cannot start the local JobCard server. Check whether the configured port is already in use.", err)
	}
	go serveHTTP(srv, listener, *tlsCert, *tlsKey)
	if *openBrowser && *static != "" {
		if err := openBrowserURL(uiURL); err != nil {
			logFailure("browser_open_failed", err)
			showTrayError("JobCard", "Could not open the web UI. You can still open it from the tray menu.")
		}
	}
	if *showTray && runtime.GOOS == "windows" && !*apiOnly {
		action, exiting := runTray(uiURL, config)
		if exiting {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			if err := srv.Shutdown(ctx); err != nil {
				logFailure("http_server_shutdown_failed", err)
			}
			cancel()
			return
		}
		if action.kind != "" {
			restartConfig, err := applyTrayAction(action, config, configPath, srv, svc)
			if err != nil {
				logFailure("tray_settings_apply_failed", err)
				showTrayError("JobCard settings", "The selected folder setting could not be applied. Review jobcard.log.")
				if restartErr := restartApplication(restartConfig); restartErr != nil {
					logFailure("application_restart_failed", restartErr)
					showTrayError("JobCard", "JobCard could not restart. Start it again manually and review jobcard.log.")
				}
				return
			}
			if err := restartApplication(restartConfig); err != nil {
				logFailure("application_restart_failed", err)
				showTrayError("JobCard", "Settings were saved, but JobCard could not restart. Start it again manually and review jobcard.log.")
			}
		}
		return
	}
	if err := waitForShutdown(srv); err != nil {
		logFailure("application_shutdown_failed", err)
		fatalStartup("JobCard could not shut down cleanly. Review jobcard.log.")
	}
}

func validateNetworkConfig(addr, token, certFile, keyFile string, apiOnly bool) error {
	loopback := api.IsLoopbackAddr(addr)
	tlsEnabled := certFile != "" || keyFile != ""
	if tlsEnabled && (certFile == "" || keyFile == "") {
		return errors.New("both --tls-cert and --tls-key are required when enabling TLS")
	}
	if !loopback && !apiOnly {
		return errors.New("non-loopback access requires --api-only until browser login is implemented")
	}
	if !loopback && token == "" {
		return errors.New("non-loopback access requires --token or JOBCARD_TOKEN")
	}
	if !loopback && !tlsEnabled {
		return errors.New("non-loopback access requires TLS; supply --tls-cert and --tls-key or use a TLS reverse proxy with a loopback listener")
	}
	return nil
}

func logFailure(event string, err error) {
	if err == nil {
		return
	}
	log.Printf("event=%s error_type=%T", event, err)
}

func fatalStartupError(event, message string, err error) {
	logFailure(event, err)
	fatalStartup(message)
}

func fatalStartup(message string) {
	log.Printf("event=application_startup_failed message=%q", message)
	showTrayError("JobCard could not start", message)
	os.Exit(1)
}

func serveHTTP(srv *http.Server, listener net.Listener, certFile, keyFile string) {
	var err error
	if certFile != "" {
		err = srv.ServeTLS(listener, certFile, keyFile)
	} else {
		err = srv.Serve(listener)
	}
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		logFailure("http_server_failed", err)
	}
}

func waitForShutdown(srv *http.Server) error {
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	<-sigCh
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	return nil
}

func apiURL(addr string, secure bool) string {
	scheme := "http"
	if secure {
		scheme = "https"
	}
	return scheme + "://" + strings.TrimSpace(addr) + "/api/v1"
}

func appURL(addr string, secure bool) string {
	scheme := "http"
	if secure {
		scheme = "https"
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return scheme + "://127.0.0.1:8080"
	}
	if host == "" || host == "0.0.0.0" || host == "::" || host == "[::]" {
		host = "127.0.0.1"
	}
	if strings.Contains(host, ":") && !strings.HasPrefix(host, "[") {
		host = "[" + host + "]"
	}
	return fmt.Sprintf("%s://%s:%s", scheme, strings.Trim(host, "[]"), port)
}

func findStaticDir() string {
	searches := []string{
		"dist",
		filepath.Join("..", "dist"),
	}
	if exe, err := os.Executable(); err == nil {
		searches = append(searches,
			filepath.Join(filepath.Dir(exe), "dist"),
			filepath.Join(filepath.Dir(exe), "cmd", "jobcard", "dist"),
			filepath.Join(filepath.Dir(exe), "..", "dist"),
		)
	}
	for _, candidate := range searches {
		if candidate == "" {
			continue
		}
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			if _, err := os.Stat(filepath.Join(candidate, "index.html")); err == nil {
				return candidate
			}
		}
	}
	return ""
}

func extractBundledUI() (string, error) {
	entries, err := fs.ReadDir(bundledUI, "dist")
	if err != nil {
		return "", fmt.Errorf("read embedded dist: %w", err)
	}
	if len(entries) == 0 {
		return "", errors.New("embedded dist is empty")
	}
	tempDir, err := os.MkdirTemp("", "jobcard-ui-*")
	if err != nil {
		return "", fmt.Errorf("create temp dir: %w", err)
	}
	if err := copyEmbeddedDir(bundledUI, "dist", tempDir); err != nil {
		_ = os.RemoveAll(tempDir)
		return "", fmt.Errorf("copy embedded dist: %w", err)
	}
	if _, err := os.Stat(filepath.Join(tempDir, "index.html")); err != nil {
		_ = os.RemoveAll(tempDir)
		return "", fmt.Errorf("embedded dist missing index.html: %w", err)
	}
	return tempDir, nil
}

func copyEmbeddedDir(root fs.FS, srcDir, dstDir string) error {
	return fs.WalkDir(root, srcDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(srcDir, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dstDir, filepath.FromSlash(rel))
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := fs.ReadFile(root, path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
}

type trayAction struct {
	kind string
	path string
}

func runTray(ui string, config appConfig) (trayAction, bool) {
	var action trayAction
	exiting := false
	systray.Run(func() {
		systray.SetTitle("JobCard")
		systray.SetTooltip("JobCard")
		openItem := systray.AddMenuItem("Open JobCard", "Open the JobCard web UI")
		systray.AddSeparator()
		openData := systray.AddMenuItem("Open data folder", config.DataDir)
		changeData := systray.AddMenuItem("Move data to folder...", "Move current JobCard data; destination must be empty")
		openClients := systray.AddMenuItem("Open client files folder", config.ClientsDir)
		changeClients := systray.AddMenuItem("Choose client files folder...", "Change where exported client files are saved")
		openTemplates := systray.AddMenuItem("Open templates folder", config.TemplatesDir)
		changeTemplates := systray.AddMenuItem("Choose templates folder...", "Change which editable Word templates are used")
		systray.AddSeparator()
		exitItem := systray.AddMenuItem("Exit", "Exit the JobCard app")
		for {
			select {
			case <-openItem.ClickedCh:
				if err := openBrowserURL(ui); err != nil {
					logFailure("browser_open_failed", err)
					showTrayError("JobCard", "Could not open the JobCard web UI.")
				}
			case <-openData.ClickedCh:
				openTrayFolder(config.DataDir)
			case <-changeData.ClickedCh:
				action = chooseTrayFolder("data", config.DataDir, "Choose JobCard data folder")
				if action.kind != "" {
					systray.Quit()
					return
				}
			case <-openClients.ClickedCh:
				openTrayFolder(config.ClientsDir)
			case <-changeClients.ClickedCh:
				action = chooseTrayFolder("clients", config.ClientsDir, "Choose client files folder")
				if action.kind != "" {
					systray.Quit()
					return
				}
			case <-openTemplates.ClickedCh:
				openTrayFolder(config.TemplatesDir)
			case <-changeTemplates.ClickedCh:
				action = chooseTrayFolder("templates", config.TemplatesDir, "Choose editable templates folder")
				if action.kind != "" {
					systray.Quit()
					return
				}
			case <-exitItem.ClickedCh:
				exiting = true
				systray.Quit()
				return
			}
		}
	}, func() {})
	return action, exiting
}

func chooseTrayFolder(kind, current, description string) trayAction {
	selected, err := selectFolder(current, description)
	if err != nil {
		logFailure("folder_picker_failed", err)
		showTrayError("JobCard settings", "The folder picker could not be opened. Review jobcard.log.")
		return trayAction{}
	}
	if selected == "" || samePath(selected, current) {
		return trayAction{}
	}
	return trayAction{kind: kind, path: selected}
}

func openTrayFolder(path string) {
	if err := ensurePrivateDirectory(path); err != nil {
		logFailure("folder_open_prepare_failed", err)
		showTrayError("JobCard", "The selected folder could not be prepared. Review jobcard.log.")
		return
	}
	if err := openLocation(path); err != nil {
		logFailure("folder_open_failed", err)
		showTrayError("JobCard", "The selected folder could not be opened. Review jobcard.log.")
	}
}

func restartAfterAction(action trayAction, config appConfig, configPath string, srv *http.Server, svc *core.Service) {
	next, err := applyTrayAction(action, config, configPath, srv, svc)
	if err != nil {
		logFailure("data_management_restart_action_failed", err)
		if serverStillListening(srv.Addr) {
			return
		}
		if restartErr := restartApplication(config); restartErr != nil {
			logFailure("application_restart_failed", restartErr)
			os.Exit(1)
		}
		os.Exit(0)
	}
	if err := restartApplication(next); err != nil {
		logFailure("application_restart_failed", err)
		_ = saveAppConfig(configPath, config)
		if rollbackErr := restartApplication(config); rollbackErr != nil {
			logFailure("application_rollback_restart_failed", rollbackErr)
			os.Exit(1)
		}
	}
	os.Exit(0)
}

func serverStillListening(address string) bool {
	connection, err := net.DialTimeout("tcp", address, 200*time.Millisecond)
	if err != nil {
		return false
	}
	_ = connection.Close()
	return true
}
func applyTrayAction(action trayAction, config appConfig, configPath string, srv *http.Server, svc *core.Service) (appConfig, error) {
	var safetyBackup string
	if action.kind == "data" || action.kind == "clients" || action.kind == "templates" {
		tmp, err := os.CreateTemp("", "jobcard-pre-move-*.zip")
		if err != nil {
			return config, fmt.Errorf("prepare pre-move safety backup: %w", err)
		}
		safetyBackup = tmp.Name()
		_ = tmp.Close()
		if _, err := backup.Create(context.Background(), backup.Options{DB: svc.DB, DatabasePath: svc.DBPath, DataDir: svc.DataDir, ClientsDir: svc.ClientsDir, TemplatesDir: config.TemplatesDir, OutputPath: safetyBackup}); err != nil {
			_ = os.Remove(safetyBackup)
			return config, fmt.Errorf("create verified pre-move backup: %w", err)
		}
		if _, err := backup.Verify(context.Background(), safetyBackup); err != nil {
			return config, fmt.Errorf("verify pre-move backup: %w (backup retained at %s)", err, safetyBackup)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	shutdownErr := srv.Shutdown(ctx)
	cancel()
	if shutdownErr != nil {
		return config, fmt.Errorf("stop the JobCard server before changing folders: %w", shutdownErr)
	}
	if err := svc.Close(); err != nil {
		return config, fmt.Errorf("close current database: %w", err)
	}

	next := config
	switch action.kind {
	case "data":
		if err := moveDataDirectory(config.DataDir, action.path); err != nil {
			return config, err
		}
		next.DataDir = action.path
		next.ClientsDir = rebaseConfiguredPath(config.ClientsDir, config.DataDir, action.path)
		next.TemplatesDir = rebaseConfiguredPath(config.TemplatesDir, config.DataDir, action.path)
	case "profile":
		next.DataDir = filepath.Join(action.path, "data")
		next.ClientsDir = filepath.Join(action.path, "clients")
		next.TemplatesDir = filepath.Join(action.path, "templates")
	case "clients":
		if err := moveDataDirectory(config.ClientsDir, action.path); err != nil {
			return config, fmt.Errorf("move client files folder: %w", err)
		}
		next.ClientsDir = action.path
	case "templates":
		if err := moveDataDirectory(config.TemplatesDir, action.path); err != nil {
			return config, fmt.Errorf("move templates folder: %w", err)
		}
		next.TemplatesDir = action.path
	default:
		return config, fmt.Errorf("unknown tray action %q", action.kind)
	}
	if err := saveAppConfig(configPath, next); err != nil {
		source, target := "", ""
		switch action.kind {
		case "data":
			source, target = next.DataDir, config.DataDir
		case "clients":
			source, target = next.ClientsDir, config.ClientsDir
		case "templates":
			source, target = next.TemplatesDir, config.TemplatesDir
		}
		if source != "" {
			if rollbackErr := moveDataDirectory(source, target); rollbackErr != nil {
				return next, fmt.Errorf("save settings: %v; restore old folder location: %w", err, rollbackErr)
			}
		}
		return config, err
	}
	if safetyBackup != "" {
		_ = os.Remove(safetyBackup)
	}
	return next, nil
}
