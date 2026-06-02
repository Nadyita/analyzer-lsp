package main

import (
	"flag"
	"os"
	"path/filepath"

	"analyzer-lsp/config"
	"analyzer-lsp/logger"
	"analyzer-lsp/lsp"
)

func main() {
	var configPath string
	var logFile string
	flag.StringVar(&configPath, "c", config.DefaultConfigPath(), "Path to the TOML configuration file")
	flag.StringVar(&logFile, "logfile", "", "Path to the log file (optional)")
	flag.Parse()

	if logFile != "" {
		if err := logger.Init(logFile); err != nil {
			// Can't use logger yet, fallback to stderr.
			os.Stderr.WriteString("Failed to initialize logger: " + err.Error() + "\n")
			os.Exit(1)
		}
		defer logger.Close()
	}

	if configPath == "" {
		configPath = config.DefaultConfigPath()
	}

	if !filepath.IsAbs(configPath) {
		if cwd, err := os.Getwd(); err == nil {
			configPath = filepath.Join(cwd, configPath)
		}
	}

	logger.Infof("Starting analyzer-lsp")
	logger.Infof("Config path: %s", configPath)

	cfg, err := config.Load(configPath)
	if err != nil {
		logger.Errorf("Failed to load configuration: %v", err)
		os.Exit(1)
	}

	logger.Infof("Configuration loaded from %s", configPath)
	logger.Infof("Global debounce: %dms, timeout: %ds", cfg.Global.DebounceMs, cfg.Global.TimeoutSeconds)
	logger.Infof("Configured tools: %d", len(cfg.Tools))
	for _, t := range cfg.Tools {
		logger.Infof("  - %s: command=%s args=%v triggers=%v format=%s stdin=%v", t.Name, t.Command, t.Args, t.Triggers, t.Format, t.Stdin)
	}

	store := lsp.NewDocumentStore()
	server := lsp.NewServer(os.Stdin, os.Stdout)
	writer := &lsp.NotificationWriter{Server: server}
	handler := lsp.NewMethodHandler(cfg, store, writer)
	server.SetHandler(handler)

	logger.Infof("Server starting...")
	if err := server.Run(); err != nil {
		logger.Errorf("Server error: %v", err)
		os.Exit(1)
	}
	logger.Infof("Server stopped")
}
