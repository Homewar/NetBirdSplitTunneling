package driver

import (
	"errors"
	"fmt"
	split "github.com/asciimoth/mullvad-split-tunnel-go"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"strings"
	"unsafe"
)

const journalPath = `SOFTWARE\NetBirdSplitTunnel\Recovery`
const journalValue = "Sublayers"

type layerKeys [2]windows.GUID

func recorded() (layerKeys, bool, error) {
	var keys layerKeys
	k, e := registry.OpenKey(registry.LOCAL_MACHINE, journalPath, registry.QUERY_VALUE)
	if errors.Is(e, registry.ErrNotExist) {
		return keys, false, nil
	}
	if e != nil {
		return keys, false, e
	}
	defer k.Close()
	v, _, e := k.GetStringValue(journalValue)
	if errors.Is(e, registry.ErrNotExist) {
		return keys, false, nil
	}
	if e != nil {
		return keys, false, e
	}
	a := strings.Fields(v)
	if len(a) != 2 {
		return keys, true, errors.New("повреждён журнал WFP")
	}
	for i := range a {
		keys[i], e = windows.GUIDFromString(a[i])
		if e != nil || keys[i] == (windows.GUID{}) {
			return keys, true, errors.New("повреждён GUID в журнале WFP")
		}
	}
	return keys, true, nil
}
func HasJournal() (bool, error) { _, ok, e := recorded(); return ok, e }
func reserve() (keys layerKeys, err error) {
	if ok, e := HasJournal(); e != nil || ok {
		return keys, errors.Join(errors.New("требуется восстановление журнала WFP"), e)
	}
	for i := range keys {
		keys[i], err = windows.GenerateGUID()
		if err != nil {
			return
		}
	}
	k, _, err := registry.CreateKey(registry.LOCAL_MACHINE, journalPath, registry.SET_VALUE)
	if err != nil {
		return keys, err
	}
	defer k.Close()
	return keys, k.SetStringValue(journalValue, keys[0].String()+" "+keys[1].String())
}
func (keys layerKeys) protocol() (split.Sublayers, error) {
	a, e := split.ParseGUID(keys[0].String())
	if e != nil {
		return split.Sublayers{}, e
	}
	b, e := split.ParseGUID(keys[1].String())
	return split.Sublayers{Baseline: a, DNS: b}, e
}

// FWPM_SUBLAYER0 из fwpmtypes.h. Объекты живут дольше сеанса BFE клиента.
type byteBlob struct {
	size uint32
	data *byte
}
type sublayer struct {
	key               windows.GUID
	name, description *uint16
	flags             uint32
	provider          *windows.GUID
	data              byteBlob
	weight            uint16
}

var wfp = windows.NewLazySystemDLL("fwpuclnt.dll")
var openEngine = wfp.NewProc("FwpmEngineOpen0")
var closeEngine = wfp.NewProc("FwpmEngineClose0")
var beginTxn = wfp.NewProc("FwpmTransactionBegin0")
var abortTxn = wfp.NewProc("FwpmTransactionAbort0")
var commitTxn = wfp.NewProc("FwpmTransactionCommit0")
var addLayer = wfp.NewProc("FwpmSubLayerAdd0")
var removeLayer = wfp.NewProc("FwpmSubLayerDeleteByKey0")

//go:uintptrescapes
func invoke(proc *windows.LazyProc, args ...uintptr) error {
	rc, _, _ := proc.Call(args...)
	if rc != 0 {
		return fmt.Errorf("%s: %w", proc.Name, windows.Errno(rc))
	}
	return nil
}
func (keys layerKeys) change(add bool) (err error) {
	var engine windows.Handle
	if err = invoke(openEngine, 0, 10, 0, 0, uintptr(unsafe.Pointer(&engine))); err != nil {
		return
	}
	defer func() { err = errors.Join(err, invoke(closeEngine, uintptr(engine))) }()
	if err = invoke(beginTxn, uintptr(engine), 0); err != nil {
		return
	}
	committed := false
	defer func() {
		if !committed {
			err = errors.Join(err, invoke(abortTxn, uintptr(engine)))
		}
	}()
	for i, key := range keys {
		if add {
			name, _ := windows.UTF16PtrFromString([]string{"NetBird Split Tunnel baseline", "NetBird Split Tunnel DNS"}[i])
			row := sublayer{key: key, name: name, weight: uint16(0x7100 + i)}
			err = invoke(addLayer, uintptr(engine), uintptr(unsafe.Pointer(&row)), 0)
		} else {
			err = invoke(removeLayer, uintptr(engine), uintptr(unsafe.Pointer(&key)))
			if errors.Is(err, windows.Errno(windows.FWP_E_SUBLAYER_NOT_FOUND)) {
				err = nil
			}
		}
		if err != nil {
			return
		}
	}
	err = invoke(commitTxn, uintptr(engine))
	committed = err == nil
	return
}
func (keys layerKeys) cleanup() error {
	if err := keys.change(false); err != nil {
		return err
	}
	k, e := registry.OpenKey(registry.LOCAL_MACHINE, journalPath, registry.SET_VALUE)
	if e != nil {
		return e
	}
	defer k.Close()
	return k.DeleteValue(journalValue)
}
