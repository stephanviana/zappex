package browser

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

type lockReceipt struct {
	PID int   `json:"pid"`
	At  int64 `json:"at"`
}

// AcquireLaunchLock serializes starting the dedicated Chrome instance.
func AcquireLaunchLock(home string) (func(), error) {
	return acquireExclusiveLock(filepath.Join(home, "launch.lock"), "launch_locked", "Já existe outra inicialização do Chrome em andamento.")
}

// ReserveBrowser serializes browser UI / CDP operations against the dedicated Chrome profile.
func ReserveBrowser(home string) (func(), error) {
	return acquireExclusiveLock(filepath.Join(home, "browser-operation.lock"), "browser_busy", "O navegador dedicado está ocupado com outra operação.")
}

// AcquireWorkerLock prevents multiple local queue workers from running simultaneously for home.
func AcquireWorkerLock(home string) (func(), error) {
	return acquireExclusiveLock(filepath.Join(home, "worker.lock"), "worker_running", "Já existe um worker local ativo para esta pasta do navegador.")
}

func acquireExclusiveLock(lockPath, busyCode, busyMsg string) (func(), error) {
	if err := os.MkdirAll(filepath.Dir(lockPath), 0o700); err != nil {
		return nil, err
	}
	receipt := lockReceipt{PID: os.Getpid(), At: time.Now().UnixMilli()}
	raw, err := json.Marshal(receipt)
	if err != nil {
		return nil, err
	}

	if tryWriteExclusive(lockPath, raw) == nil {
		return makeLockReleaser(lockPath), nil
	}

	return nil, Errorf(busyCode, "%s A reserva anterior exige revisão explícita.", busyMsg)
}

func tryWriteExclusive(lockPath string, raw []byte) error {
	f, err := os.OpenFile(lockPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, wErr := f.Write(raw)
	cErr := f.Close()
	if wErr != nil {
		_ = os.Remove(lockPath)
		return wErr
	}
	return cErr
}

func makeLockReleaser(lockPath string) func() {
	pid := os.Getpid()
	return func() {
		raw, err := os.ReadFile(lockPath)
		if err != nil {
			return
		}
		var rec lockReceipt
		if json.Unmarshal(raw, &rec) == nil && rec.PID == pid {
			_ = os.Remove(lockPath)
		}
	}
}
