package app

import (
	"context"
	"log"
	"time"
)

// StartAutoBackup делает копию базы раз в сутки (при запуске и далее раз в час проверяет,
// есть ли сегодняшняя копия) и хранит последние 7. Возвращает функцию остановки.
func (a *App) StartAutoBackup() (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	run := func() {
		made, err := a.Export.Daily(ctx, a.Server.Now(), 7)
		if err != nil {
			log.Printf("автобэкап: %v", err)
			return
		}
		if made {
			log.Printf("автобэкап сохранён в %s", a.Export.BackupDir)
		}
	}
	run()
	go func() {
		t := time.NewTicker(time.Hour)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				run()
			}
		}
	}()
	return cancel
}
