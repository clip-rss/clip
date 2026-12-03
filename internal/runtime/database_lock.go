package runtime

import (
	"context"
	"errors"
	"fmt"
	"github.com/gofrs/flock"
)

var ErrDatabaseInUse = errors.New("database is already owned by another Clip process")

type DatabaseLock struct{ file *flock.Flock }

func AcquireDatabaseLock(databasePath string) (*DatabaseLock, error) {
	f := flock.New(databasePath + ".owner.lock")
	ok, err := f.TryLock()
	if err != nil {
		return nil, fmt.Errorf("acquire database ownership lock: %w", err)
	}
	if !ok {
		return nil, ErrDatabaseInUse
	}
	return &DatabaseLock{file: f}, nil
}
func (l *DatabaseLock) Close() error {
	if l == nil || l.file == nil {
		return nil
	}
	return l.file.Unlock()
}
func (l *DatabaseLock) Start(context.Context) error { return nil }
func (l *DatabaseLock) Stop(context.Context) error  { return l.Close() }
