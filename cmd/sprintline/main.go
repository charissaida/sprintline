package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"sprintline/internal/api"
	"sprintline/internal/config"
	"sprintline/internal/jobs"
	"sprintline/internal/push"
	"sprintline/internal/storage"
	"sprintline/internal/store"
	"sprintline/web"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "gagal:", err)
		os.Exit(1)
	}
}

func run() error {
	cmd := "serve"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	if cmd == "db" && len(os.Args) > 2 && os.Args[2] == "copy" {
		cmd = "copy"
	}
	if cmd != "serve" && cmd != "migrate" && cmd != "copy" {
		return fmt.Errorf("perintah tidak dikenal: %s (pilihan: serve, migrate, db copy)", cmd)
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	st, err := store.Open(ctx, cfg.DBDriver, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer st.Close()
	if err := st.Migrate(ctx); err != nil {
		return fmt.Errorf("migrasi: %w", err)
	}
	if cmd == "migrate" {
		slog.Info("migrasi selesai", "database", cfg.DBDriver)
		return nil
	}
	if cmd == "copy" {
		return copyDB(ctx, cfg, st)
	}
	if cfg.SMTPHost == "" {
		slog.Warn("SMTP belum diatur: email disimpan sebagai berkas", "folder", cfg.DataDir+"/outbox")
	}

	sender, err := push.New(cfg.DataDir, cfg.BaseURL)
	if err != nil {
		return fmt.Errorf("kunci push: %w", err)
	}
	worker := jobs.New(st, jobs.NewMailer(cfg), cfg.BaseURL, storage.New(cfg.FilesDir()), sender)
	var wg sync.WaitGroup
	wg.Go(func() { worker.Run(ctx) })
	defer wg.Wait()
	defer stop()

	handler := api.New(cfg, st, worker.Wake, sender.PublicKey(), web.Files())
	srv := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    16 << 10,
	}
	srv.RegisterOnShutdown(handler.Close)
	failed := make(chan error, 1)
	go func() { failed <- srv.ListenAndServe() }()
	slog.Info("Sprintline berjalan", "alamat", cfg.BaseURL, "listen", cfg.ListenAddr, "database", cfg.DBDriver)

	select {
	case err := <-failed:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shutdown)
}

// copyDB menyalin data SQLite ke PostgreSQL. Alamat tujuan dibaca dari argumen atau
// COPY_TO_DATABASE_URL, agar password tidak harus tertulis di riwayat terminal.
func copyDB(ctx context.Context, cfg config.Config, from *store.Store) error {
	url := os.Getenv("COPY_TO_DATABASE_URL")
	if len(os.Args) > 3 {
		url = os.Args[3]
	}
	if cfg.DBDriver != "sqlite" || url == "" {
		return errors.New("pemakaian: hentikan aplikasi, lalu jalankan \"sprintline db copy postgres://...\" saat DB_DRIVER=sqlite")
	}
	to, err := store.Open(ctx, "postgres", url)
	if err != nil {
		return err
	}
	defer to.Close()
	if err := to.Migrate(ctx); err != nil {
		return fmt.Errorf("migrasi database tujuan: %w", err)
	}
	if err := from.CopyTo(ctx, to, func(table string, rows int) { fmt.Printf("%-20s %d baris\n", table, rows) }); err != nil {
		return err
	}
	fmt.Println("Selesai. Atur DB_DRIVER=postgres dan DATABASE_URL di .env, lalu jalankan aplikasi. Berkas SQLite tidak diubah.")
	return nil
}
