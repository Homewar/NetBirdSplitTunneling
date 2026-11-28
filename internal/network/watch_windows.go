package network

import (
	"errors"
	w "golang.zx2c4.com/wireguard/windows/tunnel/winipcfg"
)

// Буфер в одно событие объединяет серию уведомлений при пересоздании адаптера.
func Watch() (<-chan struct{}, func() error, error) {
	ch := make(chan struct{}, 1)
	notify := func() {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
	r, e := w.RegisterRouteChangeCallback(func(_ w.MibNotificationType, _ *w.MibIPforwardRow2) { notify() })
	if e != nil {
		return nil, nil, e
	}
	a, e := w.RegisterUnicastAddressChangeCallback(func(_ w.MibNotificationType, _ *w.MibUnicastIPAddressRow) { notify() })
	if e != nil {
		return nil, nil, errors.Join(e, r.Unregister())
	}
	i, e := w.RegisterInterfaceChangeCallback(func(_ w.MibNotificationType, _ *w.MibIPInterfaceRow) { notify() })
	if e != nil {
		return nil, nil, errors.Join(e, a.Unregister(), r.Unregister())
	}
	return ch, func() error { return errors.Join(i.Unregister(), a.Unregister(), r.Unregister()) }, nil
}
