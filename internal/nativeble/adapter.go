package nativeble

import (
	"context"
	"errors"
	"fmt"
	"inkperch/internal/link"
	"runtime"
	"sort"
	"sync"
	"time"
	"tinygo.org/x/bluetooth"
)

var serviceUUID, _ = bluetooth.ParseUUID(link.ServiceID)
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
	if err := r.adapter.Enable(); err != nil {
		return fmt.Errorf("蓝牙不可用，请检查系统权限：%w", err)
	}
	r.enabled = true
	return nil
}
func (r *Adapter) Scan(ctx context.Context) ([]link.DeviceInfo, error) {
	if err := r.enable(); err != nil {
		return nil, err
	}
	var mu sync.Mutex
	found := map[string]bluetooth.Address{}
	finished := make(chan error, 1)
	// Scan blocks until StopScan. Callbacks can originate on a native thread.
	go func() {
		finished <- r.adapter.Scan(func(_ *bluetooth.Adapter, res bluetooth.ScanResult) {
			if !res.HasServiceUUID(serviceUUID) {
				return
			}
			mu.Lock()
			found[res.Address.String()] = res.Address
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
	if err != nil {
		return nil, err
	}
	mu.Lock()
	defer mu.Unlock()
	list := []link.DeviceInfo{}
	r.peers = map[string]bluetooth.Address{}
	for id, addr := range found {
		r.peers[id] = addr
		list = append(list, link.DeviceInfo{ID: id, Name: "InkPerch"})
	}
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
