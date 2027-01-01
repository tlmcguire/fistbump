// Command fistbump-core is the backend process the Tauri host starts. It serves the API on loopback,
// prints the chosen port on stdout, and exits when stdin closes.
package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/agent"
	"github.com/tlmcguire/fistbump/backend/internal/ai"
	"github.com/tlmcguire/fistbump/backend/internal/api"
	"github.com/tlmcguire/fistbump/backend/internal/connectors"
	"github.com/tlmcguire/fistbump/backend/internal/connectors/ashby"
	"github.com/tlmcguire/fistbump/backend/internal/connectors/greenhouse"
	"github.com/tlmcguire/fistbump/backend/internal/connectors/lever"
	"github.com/tlmcguire/fistbump/backend/internal/cost"
	"github.com/tlmcguire/fistbump/backend/internal/db"
	"github.com/tlmcguire/fistbump/backend/internal/logos"
	"github.com/tlmcguire/fistbump/backend/internal/outbound"
	"github.com/tlmcguire/fistbump/backend/internal/parser"
	"github.com/tlmcguire/fistbump/backend/internal/pdf"
	"github.com/tlmcguire/fistbump/backend/internal/secure"
	"github.com/tlmcguire/fistbump/backend/internal/store"
)

// settingDays reads a number of days from the settings, falling back to def when it is missing
// or below one.
func settingDays(value any, def int) int {
	n, _ := value.(int)
	if n < 1 {
		return def
	}
	return n
}

// version is reported by GET /v1/health. Release builds can set it with -ldflags "-X main.version=...".
var version = "dev"

const (
	dbFile          = "fistbump.db"
	shutdownTimeout = 5 * time.Second
	cacheMaxAge     = 24 * time.Hour
	listingCacheAge = 7 * 24 * time.Hour
)

func main() {
	runMain := run
	if len(os.Args) > 1 && os.Args[1] == "mcp" {
		runMain = func() error { return agent.Run(context.Background(), version, os.Args[2:]) }
	}
	if err := runMain(); err != nil {
		fmt.Fprintln(os.Stderr, "fistbump-core:", err)
		os.Exit(1)
	}
}

func run() error {
	dataDir := flag.String("data-dir", "", "directory for the database and other app data")
	flag.Parse()
	started := time.Now()

	token := os.Getenv("FISTBUMP_TOKEN")
	if token == "" {
		return errors.New("FISTBUMP_TOKEN is not set")
	}
	// The bearer authenticates the host to this process. Child processes need their own credentials.
	os.Unsetenv("FISTBUMP_TOKEN")
	if *dataDir == "" {
		return errors.New("--data-dir is required")
	}
	if err := os.MkdirAll(*dataDir, 0o700); err != nil {
		return fmt.Errorf("creating data directory: %w", err)
	}

	// The host passes the data key from the OS keychain. It is read once and removed from the environment,
	// as the token is, so child processes (llama-server) never inherit it.
	dataKey, keySource, err := secure.LoadKey(os.Getenv("FISTBUMP_DATA_KEY"), *dataDir)
	os.Unsetenv("FISTBUMP_DATA_KEY")
	if err != nil {
		return fmt.Errorf("loading the data key: %w", err)
	}
	slog.Info("startup: data key ready", "source", keySource)

	conn, err := db.Open(filepath.Join(*dataDir, dbFile))
	if err != nil {
		return fmt.Errorf("opening database: %w", err)
	}
	defer conn.Close()
	slog.Info("startup: database open", "ms", time.Since(started).Milliseconds())

	st := store.New(conn)
	intelCipher, err := secure.New(dataKey)
	if err != nil {
		return fmt.Errorf("data key: %w", err)
	}
	// The documents the person writes are sealed with the same key. An old clear-text database is
	// resealed once here; without a usable key the columns pass through in the clear rather than
	// losing the data.
	store.SetDocCipher(intelCipher)
	if err := st.SealLegacy(context.Background()); err != nil {
		return fmt.Errorf("sealing legacy documents: %w", err)
	}
	if keySource != "keychain" {
		slog.Warn("the data key is read from a file next to the database, not the keychain; sealed documents are only as protected as that file")
	}

	// A round left queued or running by the last launch can never finish, so mark it failed.
	if n, err := st.FailInterrupted(context.Background()); err != nil {
		slog.Warn("marking interrupted rounds", "error", err)
	} else if n > 0 {
		slog.Info("marked interrupted rounds as failed", "rounds", n)
	}

	// Settings are read once here and reused: the remote provider is configured from this snapshot
	// below, and the background maintenance goroutine reads the same values for the job cleanup.
	values, err := st.GetSettings(context.Background())
	if err != nil {
		slog.Warn("reading the settings", "error", err)
		values = map[string]any{}
	}
	// Item 47: the person's own skill aliases join the dictionary before the first search, so
	// gap analysis and skill-first search know them from launch.
	if aliases, ok := values["search.skill_aliases"].(map[string]string); ok {
		parser.ApplyUserAliases(aliases)
	}

	// Suggestion rounds and background updaters run under this context; it is canceled before shutdown.
	roundsCtx, stopRounds := context.WithCancel(context.Background())
	defer stopRounds()

	// Item 69: record every request that leaves this computer, before anything sends one.
	outLog := outbound.NewLog(conn)
	outLog.Start(roundsCtx)
	outbound.Install(outLog.Record)

	// Refresh cost-of-living, pay, tax, and benefits source citations in-app every 30 days.
	cost.StartUpdater(roundsCtx, *dataDir, "")
	// Refresh public ATS board catalog in-app every 30 days.
	connectors.StartBoardUpdater(roundsCtx, *dataDir, "")

	// Search results are cached in the database. Files from the earlier on-disk cache are not used.
	gh := greenhouse.NewClient()
	gh.Cache = greenhouse.NewCache(conn)
	leverClient := lever.NewClient()
	ashbyClient := ashby.NewClient()
	connectors.StartListingCacheUpdater(roundsCtx,
		connectors.ListingCacheSource{
			Name:        "greenhouse",
			StaleBoards: gh.Cache.BoardsStaleBefore,
			Refresh: func(ctx context.Context, board string) error {
				_, err := gh.ListBoard(ctx, board)
				return err
			},
		},
		connectors.ListingCacheSource{
			Name: "lever",
			StaleBoards: func(_ context.Context, cutoff time.Time) ([]string, error) {
				return leverClient.BoardsStaleBefore(cutoff), nil
			},
			Refresh: func(ctx context.Context, board string) error {
				_, err := leverClient.ListBoard(ctx, board)
				return err
			},
		},
		connectors.ListingCacheSource{
			Name: "ashby",
			StaleBoards: func(_ context.Context, cutoff time.Time) ([]string, error) {
				return ashbyClient.BoardsStaleBefore(cutoff), nil
			},
			Refresh: func(ctx context.Context, board string) error {
				_, err := ashbyClient.ListBoard(ctx, board)
				return err
			},
		},
	)

	logoFetcher := logos.New(conn)

	// The AI engines. The remote key is not stored here; the Tauri host sends it with PUT /v1/ai/remote
	// after every start. A keyless provider on this computer (Ollama) works from the settings alone.
	settings := st
	remote := ai.NewRemote()
	{
		baseURL, _ := values["ai.remote.base_url"].(string)
		model, _ := values["ai.remote.model"].(string)
		provider, _ := values["ai.remote.provider"].(string)
		if baseURL != "" {
			if err := remote.Configure(baseURL, model, "", provider); err != nil {
				slog.Warn("ignoring the saved remote provider", "error", err)
			}
		}
	}
	local := ai.NewLocal(*dataDir, func() (string, time.Duration) {
		values, err := settings.GetSettings(context.Background())
		if err != nil {
			return "", 0
		}
		id, _ := values["ai.selected_model"].(string)
		minutes, _ := values["ai.idle_minutes"].(int)
		return id, time.Duration(minutes) * time.Minute
	})
	local.EmbedModelID = func() string {
		values, err := settings.GetSettings(context.Background())
		if err != nil {
			return ""
		}
		id, _ := values["search.embedding_model"].(string)
		return id
	}
	if local.Binary == "" {
		slog.Info("llama-server is not next to fistbump-core; the local engine is off")
	}
	defer local.Stop()

	nonce := make([]byte, 32)
	rand.Read(nonce)
	instance := hex.EncodeToString(nonce)
	handler := api.New(api.Config{
		Outbound:      outLog,
		AgentInstance: instance,
		DataKey:       dataKey,
		DataKeySource: keySource,

		DB:          conn,
		Greenhouse:  gh,
		Lever:       leverClient,
		Ashby:       ashbyClient,
		Searcher:    gh,
		Logos:       logoFetcher,
		DataDir:     *dataDir,
		Caches:      []api.CacheClearer{gh.Cache, leverClient, ashbyClient, logoFetcher},
		Token:       token,
		Version:     version,
		PDF:         pdf.RenderFile,
		PDFStyled:   pdf.RenderStyled,
		Engines:     ai.Engines{Local: local, Remote: remote, Rules: ai.Rules{}},
		Remote:      remote,
		Local:       local,
		BaseContext: roundsCtx,
	})

	// Port 0 lets the OS pick a free port. Binding to 127.0.0.1 keeps the API off the network.
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return fmt.Errorf("listening: %w", err)
	}
	go handler.RunSavedSearchSchedules(roundsCtx)
	go handler.RunJobAlertInbox(roundsCtx)
	// Item 70: the database integrity check, at most once a day.
	go handler.RunIntegrityCheck(roundsCtx)
	server := &http.Server{Handler: handler, ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second}

	serveErr := make(chan error, 1)
	go func() { serveErr <- server.Serve(listener) }()

	// The Tauri host reads this line to find the port. Everything else goes to stderr.
	port := listener.Addr().(*net.TCPAddr).Port
	endpoint := agent.Endpoint{Port: port, Instance: instance}
	if err := agent.Publish(*dataDir, endpoint); err != nil {
		slog.Warn("publishing the agent endpoint", "error", err)
	} else {
		defer agent.RemoveEndpoint(*dataDir, endpoint)
	}
	fmt.Printf("PORT=%d\n", port)
	slog.Info("startup: listening", "ms", time.Since(started).Milliseconds())

	// Startup maintenance runs after the port is announced, so nothing here blocks the first
	// request. Jobs are cleaned up at startup: an old job nobody tracks is thrown away, and a
	// job in the Trash is deleted once it has been there for jobs.trash_days. The check runs at
	// startup only: the app is not always on, and a job can wait for the next launch.
	go func() {
		maintenanceStart := time.Now()
		// Files from the earlier on-disk cache are not used.
		os.RemoveAll(filepath.Join(*dataDir, "cache", "greenhouse"))
		// What the person saved is learned from before the cleanup below can throw an old job away.
		if values["intelligence.learning"] != "off" {
			if _, err := store.NewIntel(st, intelCipher).Sync(context.Background()); err != nil {
				slog.Warn("learning from saved jobs", "error", err)
			}
		}
		retentionDays := settingDays(values["jobs.retention_days"], 30)
		trashDays := settingDays(values["jobs.trash_days"], 7)
		if n, err := st.OldJobs(context.Background(), retentionDays, false); err != nil {
			slog.Warn("removing old jobs", "error", err)
		} else if n > 0 {
			slog.Info("removed old jobs", "jobs", n, "days", retentionDays)
		}
		if n, err := st.TrashedJobs(context.Background(), trashDays, false); err != nil {
			slog.Warn("purging the trash", "error", err)
		} else if n > 0 {
			slog.Info("purged the trash", "jobs", n, "days", trashDays)
		}
		// Cached results older than the cache ages are of no use: listings revalidate after
		// 6 hours and descriptions expire after 24.
		if n, err := gh.Cache.PurgeListingsOlderThan(listingCacheAge); err != nil {
			slog.Warn("purging old Greenhouse listing snapshots", "error", err)
		} else if n > 0 {
			slog.Info("purged old Greenhouse listing snapshots", "rows", n)
		}
		if n, err := gh.Cache.PurgeDescriptionsOlderThan(cacheMaxAge); err != nil {
			slog.Warn("purging old Greenhouse descriptions", "error", err)
		} else if n > 0 {
			slog.Info("purged old Greenhouse descriptions", "rows", n)
		}
		if _, err := logoFetcher.PurgeOlderThan(cacheMaxAge); err != nil {
			slog.Warn("purging the logo cache", "error", err)
		}
		slog.Info("startup: maintenance done", "ms", time.Since(maintenanceStart).Milliseconds())
		// A long-running app would otherwise keep expired cache rows until the next launch.
		for range time.Tick(time.Hour) {
			if _, err := gh.Cache.PurgeListingsOlderThan(listingCacheAge); err != nil {
				slog.Warn("purging old Greenhouse listing snapshots", "error", err)
			}
			if _, err := gh.Cache.PurgeDescriptionsOlderThan(cacheMaxAge); err != nil {
				slog.Warn("purging old Greenhouse descriptions", "error", err)
			}
			if _, err := logoFetcher.PurgeOlderThan(cacheMaxAge); err != nil {
				slog.Warn("purging the logo cache", "error", err)
			}
		}
	}()

	// stdin is a pipe from the Tauri host, so it closes when the app quits or crashes.
	stdinClosed := make(chan struct{})
	go func() {
		io.Copy(io.Discard, os.Stdin)
		close(stdinClosed)
	}()

	select {
	case err := <-serveErr:
		return fmt.Errorf("serving: %w", err)
	case <-stdinClosed:
	}

	stopRounds()
	local.Stop()
	ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		slog.Error("shutdown", "error", err)
		return err
	}
	return nil
}
