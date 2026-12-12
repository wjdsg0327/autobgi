package maintenance

import "sync"

var power struct {
	sync.Mutex
	release func()
}

// SchedulePowerAction retains permission after Windows accepts a delayed shutdown
// or reboot. The command returning does not mean the pending power action ended.
// CancelPowerAction releases it; otherwise the OS ends this process at shutdown.
func SchedulePowerAction(action func() error) error {
	power.Lock()
	defer power.Unlock()
	release, err := AcquirePowerAction()
	if err != nil {
		return err
	}
	if err := action(); err != nil {
		release()
		return err
	}
	if power.release != nil {
		power.release()
	}
	power.release = release
	return nil
}

// CancelPowerAction is allowed during maintenance so an already pending Windows
// shutdown can always be aborted. A failed abort keeps the reservation intact.
func CancelPowerAction(action func() error) error {
	power.Lock()
	defer power.Unlock()
	if err := action(); err != nil {
		return err
	}
	if power.release != nil {
		power.release()
		power.release = nil
	}
	return nil
}
