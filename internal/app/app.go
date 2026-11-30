// Package app собирает приложение: базу, авторизацию, веб-сервер и все модули.
package app

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"time"

	"diary/internal/auth"
	"diary/internal/contacts"
	"diary/internal/db"
	"diary/internal/export"
	"diary/internal/finance"
	"diary/internal/health"
	"diary/internal/month"
	"diary/internal/today"
	"diary/internal/web"
	"diary/internal/workouts"
)

// Config — настройки запуска.
type Config struct {
	Addr    string
	DataDir string
	TZ      string
}

// App — собранное приложение.
type App struct {
	DB     *sql.DB
	Auth   *auth.Service
	Server *web.Server
	Config Config

	Contacts  *contacts.Store
	ContactsH *contacts.Handlers
	Finance   *finance.Service
	FinanceH  *finance.Handlers
	Health    *health.Service
	HealthH   *health.Handlers
	Today     *today.Service
	Workouts  *workouts.Store
	Export    *export.Service
}

// DBPath — путь к файлу базы.
func (c Config) DBPath() string { return filepath.Join(c.DataDir, "diary.db") }

// BackupDir — папка резервных копий.
func (c Config) BackupDir() string { return filepath.Join(c.DataDir, "backups") }

// Open открывает базу, применяет миграции (с копией перед ними) и регистрирует модули.
func Open(ctx context.Context, cfg Config) (*App, error) {
	loc, err := time.LoadLocation(cfg.TZ)
	if err != nil {
		return nil, fmt.Errorf("часовой пояс %q: %w", cfg.TZ, err)
	}
	d, err := db.Open(cfg.DBPath())
	if err != nil {
		return nil, err
	}
	if err := db.Migrate(ctx, d, cfg.BackupDir()); err != nil {
		d.Close()
		return nil, err
	}
	a, err := New(d, loc, cfg.DataDir)
	if err != nil {
		d.Close()
		return nil, err
	}
	a.Config = cfg
	return a, nil
}

// New собирает приложение на уже открытой базе (используется и в тестах).
func New(d *sql.DB, loc *time.Location, dataDir string) (*App, error) {
	as := auth.New(d)
	srv, err := web.New(d, as, loc, dataDir)
	if err != nil {
		return nil, err
	}
	as.OnUserCreated(finance.InitUser)
	as.OnUserCreated(contacts.InitUser)
	as.OnUserCreated(workouts.InitUser)
	a := &App{DB: d, Auth: as, Server: srv}
	a.Contacts = &contacts.Store{DB: d}
	a.ContactsH = contacts.Register(srv, a.Contacts)
	a.Finance = &finance.Service{Store: &finance.Store{DB: d}, Loc: loc, Now: func() time.Time { return srv.NowFunc() }}
	a.FinanceH = finance.Register(srv, a.Finance)
	a.FinanceH.RegisterMore(srv)
	a.FinanceH.RegisterSettings(srv)
	a.ContactsH.DebtsCard = a.FinanceH.DebtsForContact
	a.Health = &health.Service{Store: &health.Store{DB: d}, Loc: loc}
	a.HealthH = health.Register(srv, a.Health)
	a.Today = &today.Service{Store: &today.Store{DB: d}, Finance: a.Finance, Health: a.Health}
	a.Workouts = &workouts.Store{DB: d}
	a.Today.Workouts = a.Workouts
	workouts.Register(srv, a.Workouts)
	today.Register(srv, a.Today, a.Contacts)
	month.Register(srv, a.Today, a.Contacts)
	a.Export = &export.Service{DB: d, BackupDir: filepath.Join(dataDir, "backups"), TmpDir: filepath.Join(dataDir, "tmp")}
	export.Register(srv, a.Export)
	return a, nil
}
