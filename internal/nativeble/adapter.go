package nativeble

import (
	"context"
	"errors"
	"fmt"
	"inkperch/internal/link"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
	"tinygo.org/x/bluetooth"
)

var serviceUUID, _ = bluetooth.ParseUUID(link.ServiceID)
var reversedServiceUUID = bluetooth.NewUUID(serviceUUID.BytesLittleEndian())
var charUUID, _ = bluetooth.ParseUUID(link.CharacteristicID)

type Adapter struct {
	adapter *bluetooth.Adapter
	enabled bool
	peers   map[string]bluetooth.Address
}

func New() *Adapter { return &Adapter{adapter: bluetooth.DefaultAdapter} }

type connection struct {
	bluetooth.Device
	ch bluetooth.DeviceCharacteristic
}

func (c connection) Write(b []byte) (int, error) { return c.ch.Write(b) }
func (r *Adapter) enable() error {
	if r.enabled {
		return nil
	}
	_ = r.adapter.Reset()
	if err := r.adapter.Enable(); err != nil {
		return fmt.Errorf("蓝牙不可用，请检查系统权限：%w", err)
	}
	r.enabled = true
	return nil
}

func matchesInkPerch(res bluetooth.ScanResult) bool {
	if res.HasServiceUUID(serviceUUID) || res.HasServiceUUID(reversedServiceUUID) {
		return true
	}
	return strings.EqualFold(strings.TrimSpace(res.LocalName()), "InkPerch")
}

func writeScanLog(lines []string) {
	home, err := os.UserHomeDir()
	if err != nil {
		return
	}
	dir := filepath.Join(home, ".inkperch")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return
	}
	body := fmt.Sprintf("scan at %s\n%s\n", time.Now().Format(time.RFC3339), strings.Join(lines, "\n"))
	_ = os.WriteFile(filepath.Join(dir, "ble-scan.log"), []byte(body), 0600)
}

func (r *Adapter) Scan(ctx context.Context) ([]link.DeviceInfo, error) {
	if err := r.enable(); err != nil {
		return nil, err
	}
	var mu sync.Mutex
	found := map[string]bluetooth.Address{}
	names := map[string]string{}
	seen := map[string]string{}
	callbacks := 0
	finished := make(chan error, 1)
	// Scan blocks until StopScan. Callbacks can originate on a native thread.
	go func() {
		finished <- r.adapter.Scan(func(_ *bluetooth.Adapter, res bluetooth.ScanResult) {
			id := res.Address.String()
			name := strings.TrimSpace(res.LocalName())
			uuids := res.ServiceUUIDs()
			mfg := len(res.ManufacturerData())
			matched := matchesInkPerch(res)
			mu.Lock()
			callbacks++
			if len(seen) < 50 || matched {
				seen[id] = fmt.Sprintf("id=%s rssi=%d name=%q uuids=%v mfg=%d match=%t", id, res.RSSI, name, uuids, mfg, matched)
			}
			if matched {
				found[id] = res.Address
				if name != "" {
					names[id] = name
				}
			}
			mu.Unlock()
		})
	}()
	var err error
	select {
	case err = <-finished:
	case <-time.After(6 * time.Second):
		_ = r.adapter.StopScan()
		err = <-finished
	case <-ctx.Done():
		_ = r.adapter.StopScan()
		return nil, ctx.Err()
	}
	mu.Lock()
	lines := make([]string, 0, len(seen)+1)
	lines = append(lines, fmt.Sprintf("callbacks=%d unique=%d err=%v", callbacks, len(seen), err))
	for _, line := range seen {
		lines = append(lines, line)
	}
	sort.Strings(lines[1:])
	writeScanLog(lines)
	if callbacks == 0 {
		r.enabled = false
	}
	if err != nil {
		mu.Unlock()
		return nil, err
	}
	list := []link.DeviceInfo{}
	r.peers = map[string]bluetooth.Address{}
	for id, addr := range found {
		r.peers[id] = addr
		name := names[id]
		if name == "" {
			name = "InkPerch"
		}
		list = append(list, link.DeviceInfo{ID: id, Name: name})
	}
	mu.Unlock()
	sort.Slice(list, func(i, j int) bool { return list[i].ID < list[j].ID })
	return list, nil
}

func (r *Adapter) Connect(id string) (connectionResult link.Connection, limitResult int, err error) {
	if err = r.enable(); err != nil {
		return nil, 0, err
	}
	addr, ok := r.peers[id]
	if !ok {
		addr.Set(id)
	}
	d, err := r.adapter.Connect(addr, bluetooth.ConnectionParams{})
	if err != nil {
		return nil, 0, err
	}
	defer func() {
		if err != nil {
			_ = d.Disconnect()
		}
	}()
	services, err := d.DiscoverServices([]bluetooth.UUID{serviceUUID})
	if err != nil {
		return nil, 0, err
	}
	if len(services) == 0 {
		all, allErr := d.DiscoverServices(nil)
		if allErr == nil {
			for _, svc := range all {
				if svc.UUID() == serviceUUID || svc.UUID() == reversedServiceUUID {
					services = append(services, svc)
					break
				}
			}
		}
	}
	if len(services) != 1 {
		return nil, 0, errors.New("未发现 InkPerch 服务")
	}
	chars, err := services[0].DiscoverCharacteristics([]bluetooth.UUID{charUUID})
	if err != nil {
		return nil, 0, err
	}
	if len(chars) != 1 {
		return nil, 0, errors.New("未发现 InkPerch 写入特征")
	}
	ch := chars[0]
	mtu, e := ch.GetMTU()
	limit := 20
	if e == nil && mtu > 0 {
		limit = int(mtu)
		if runtime.GOOS != "darwin" {
			limit -= 3
		}
	}
	if limit <= 8 {
		return nil, 0, errors.New("蓝牙写入长度不足")
	}
	return connection{d, ch}, min(512, limit), nil
}
