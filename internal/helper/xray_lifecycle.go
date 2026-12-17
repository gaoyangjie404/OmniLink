package helper

import "errors"

// xrayDNSLifecycle only manages DNS for the one validated Xray interface.
// The Xray child is not allowed to change the system resolver itself.
type xrayDNSLifecycle interface {
	prepare() error
	point() error
	restore() error
}

func (f *filtered) startXrayTUN(b []byte) error {
	if !hasTUN(b) {
		return errors.New("the Xray Helper only accepts enhanced-mode configurations")
	}
	// Clear the old link before reload. Xray either starts the new config
	// or brings the previous config back with a newly created link.
	if err := f.xrayDNS.restore(); err != nil {
		return err
	}
	// An existing link is permitted only for our running core. Start
	// closes it before creating its replacement.
	if !f.Core.Running() {
		if err := f.xrayDNS.prepare(); err != nil {
			return err
		}
	}
	startErr := f.Core.Start(b)
	if startErr != nil && !f.Core.Running() {
		return errors.Join(startErr, f.xrayDNS.restore())
	}
	if err := f.xrayDNS.point(); err != nil {
		return errors.Join(startErr, err, f.xrayDNS.restore(), f.Core.Stop())
	}
	return startErr
}
