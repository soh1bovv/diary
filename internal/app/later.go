package app

import (
	"context"
	"errors"
)

// Seed заполняет базу демо-данными. Реализуется на этапе 7.
func Seed(ctx context.Context, a *App) error {
	return errors.New("демо-данные появятся на этапе 7")
}

// StartAutoBackup запускает ежедневный автобэкап. Реализуется на этапе 7.
func (a *App) StartAutoBackup() (stop func()) { return func() {} }
