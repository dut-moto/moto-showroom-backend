package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	schema "moto-showroom-backend/db"
	"moto-showroom-backend/internal/api"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	dsn := os.Getenv("MYSQL_DSN")
	if dsn == "" {
		return errors.New("MYSQL_DSN is required")
	}
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{
		TranslateError: true,
		Logger: logger.New(log.New(os.Stderr, "", log.LstdFlags), logger.Config{
			LogLevel: logger.Warn, ParameterizedQueries: true,
		}),
	})
	if err != nil {
		return err
	}
	pool, err := db.DB()
	if err != nil {
		return err
	}
	defer pool.Close()
	pool.SetMaxOpenConns(10)
	pool.SetMaxIdleConns(5)
	pool.SetConnMaxLifetime(3 * time.Minute)

	if err := schema.Upgrade(db); err != nil {
		return err
	}
	demoA, demoB := os.Getenv("DEMO_PASSWORD_A"), os.Getenv("DEMO_PASSWORD_B")
	if demoA != "" || demoB != "" {
		if err := api.BootstrapDemoUsers(db, demoA, demoB); err != nil {
			return err
		}
	}
	if os.Getenv("DEMO_SEED") == "true" {
		if err := api.SeedDemoCatalog(db, time.Now()); err != nil {
			return err
		}
	}

	username, password := os.Getenv("ADMIN_USERNAME"), os.Getenv("ADMIN_PASSWORD")
	if username != "" || password != "" {
		if err := api.BootstrapAdmin(db, username, password); err != nil {
			return err
		}
	}

	addr := os.Getenv("HTTP_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	mediaDir := os.Getenv("MEDIA_DIR")
	if mediaDir == "" {
		mediaDir = "var/media"
	}
	cosImages, err := api.NewCOSImages(os.Getenv("COS_BUCKET_URL"), os.Getenv("COS_SECRET_ID"), os.Getenv("COS_SECRET_KEY"))
	if err != nil {
		return err
	}
	ossImages, err := api.NewOSSImages(os.Getenv("OSS_BUCKET"), os.Getenv("OSS_REGION"), os.Getenv("OSS_ACCESS_KEY_ID"), os.Getenv("OSS_ACCESS_KEY_SECRET"))
	if err != nil {
		return err
	}
	if cosImages != nil && ossImages != nil {
		return errors.New("configure only one object storage provider")
	}
	handler := api.New(db, os.Getenv("CONTACT_PHONE"), api.Options{
		COSImages: cosImages,
		OSSImages: ossImages,
		MediaDir:  mediaDir,
		Advisor: api.AdvisorConfig{
			Endpoint: os.Getenv("ADVISOR_ENDPOINT"),
			APIKey:   os.Getenv("ADVISOR_API_KEY"),
			Model:    os.Getenv("ADVISOR_MODEL"),
		},
		Analysis: api.AnalysisConfig{
			Endpoint: os.Getenv("ANALYSIS_ENDPOINT"),
			APIKey:   os.Getenv("ANALYSIS_API_KEY"),
			Model:    os.Getenv("ANALYSIS_MODEL"),
		},
	})
	server := &http.Server{
		Addr: addr, Handler: handler,
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second,
		WriteTimeout: 40 * time.Second, IdleTimeout: 60 * time.Second,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	errs := make(chan error, 1)
	go func() {
		log.Printf("MotoShowroom API listening on %s", addr)
		errs <- server.ListenAndServe()
	}()
	select {
	case err := <-errs:
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return server.Shutdown(shutdown)
	}
}
