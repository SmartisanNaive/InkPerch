package link

import (
	"context"
	"errors"
	"io"
	"sync"
	"time"
)

const ServiceID = "3c2d6801-91ad-43ee-872d-17763301ab10"
const CharacteristicID = "3c2d6802-91ad-43ee-872d-17763301ab10"

type Connection interface {
	io.Writer
	Connected() (bool, error)
	Disconnect() error
}
type Adapter interface {
	Scan(context.Context) ([]DeviceInfo, error)
	Connect(string) (Connection, int, error)
}
type DeviceInfo struct{ ID, Name string }
type Status struct {
	State  string     `json:"state"`
	Name   string     `json:"name"`
	Error  string     `json:"error"`
	Synced *time.Time `json:"synced,omitempty"`
	Manual bool       `json:"manual"`
	Saved  string     `json:"saved"`
}

// op serializes adapter operations. Status never waits for a scan or a GATT write.
type Radio struct {
	op             sync.Mutex
	mu             sync.RWMutex
	status         Status
	adapter        Adapter
	device         Connection
	peers          map[string]bool
	sender         *sender
	check, nextTry time.Time
	latest         latestSnapshot
}

func New(adapter Adapter) *Radio {
	return &Radio{adapter: adapter, status: Status{State: "off"}, peers: map[string]bool{}}
}
func (r *Radio) Status() Status { r.mu.RLock(); defer r.mu.RUnlock(); return r.status }
func (r *Radio) state(state string, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.status.State = state
	r.status.Error = ""
	if err != nil {
		r.status.Error = err.Error()
	}
}
func (r *Radio) Scan(ctx context.Context) ([]DeviceInfo, error) {
	r.op.Lock()
	defer r.op.Unlock()
	if r.device != nil {
		return nil, errors.New("请先断开当前设备")
	}
	r.state("scanning", nil)
	list, err := r.adapter.Scan(ctx)
	if err != nil {
		r.state("error", err)
		return nil, err
	}
	r.peers = map[string]bool{}
	for _, d := range list {
		r.peers[d.ID] = true
	}
	r.state("disconnected", nil)
	return list, nil
}
func (r *Radio) Remember(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.status.Saved = id
	if id != "" {
		r.status.Name = "InkPerch"
	}
}
func (r *Radio) Connect(id string) error {
	r.op.Lock()
	defer r.op.Unlock()
	if _, ok := r.peers[id]; !ok && (id == "" || id != r.Status().Saved) {
		return errors.New("请先扫描并选择设备")
	}
	return r.connect(id)
}
func (r *Radio) connect(id string) (err error) {
	if r.device != nil {
		return errors.New("已有设备连接")
	}
	r.state("connecting", nil)
	defer func() {
		if err != nil {
			r.nextTry = time.Now().Add(5 * time.Second)
			r.state("error", err)
		}
	}()
	d, limit, err := r.adapter.Connect(id)
	if err != nil {
		return err
	}
	r.device = d
	r.check = time.Time{}
	r.sender = &sender{writer: d, limit: limit}
	r.mu.Lock()
	r.status = Status{State: "connected", Name: "InkPerch", Saved: id}
	r.mu.Unlock()
	return nil
}
func (r *Radio) drop(manual bool, err error) {
	if r.device != nil {
		_ = r.device.Disconnect()
	}
	r.device = nil
	r.sender = nil
	r.mu.Lock()
	r.status.Manual = manual
	r.mu.Unlock()
	r.state("disconnected", err)
}
func (r *Radio) Disconnect(manual bool) { r.op.Lock(); defer r.op.Unlock(); r.drop(manual, nil) }
func (r *Radio) Forget() {
	r.op.Lock()
	defer r.op.Unlock()
	r.drop(true, nil)
	r.mu.Lock()
	r.status = Status{State: "off", Manual: true}
	r.mu.Unlock()
}
func (r *Radio) Resume() {
	r.op.Lock()
	defer r.op.Unlock()
	if !r.Status().Manual {
		r.drop(false, nil)
		r.nextTry = time.Time{}
	}
}
func (r *Radio) Run(ctx context.Context) {
	tick := time.NewTicker(80 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-tick.C:
			r.step(ctx, now)
		}
	}
}

func (r *Radio) step(ctx context.Context, now time.Time) {
	if !r.op.TryLock() {
		return
	}
	defer r.op.Unlock()
	if ctx.Err() != nil {
		return
	}
	s := r.Status()
	if r.device == nil && s.Saved != "" && !s.Manual && !now.Before(r.nextTry) {
		_ = r.connect(s.Saved)
	}
	if r.device != nil && !now.Before(r.check) {
		r.check = now.Add(time.Second)
		if ok, e := r.device.Connected(); !ok || e != nil {
			r.drop(false, e)
			r.nextTry = now.Add(time.Second)
		}
	}
	if r.sender != nil {
		if snapshot, ok := r.latest.ready(now, r.sender.seq == 0); ok {
			// Connecting may take seconds. Stamp the actual transmission, not the tick.
			sent, err := r.sender.send(ctx, snapshot, time.Now())
			if err != nil {
				r.drop(false, err)
				r.nextTry = now.Add(3 * time.Second)
			} else if sent {
				at := time.Now()
				r.mu.Lock()
				r.status.Synced = &at
				r.mu.Unlock()
			}
		}
	}
}
