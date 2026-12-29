package volume

import (
	"context"
	"errors"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	binderSet = "7"
	binderGet = "12"
	binderMin = "13"
	binderMax = "14"
	music     = "3"
)

var (
	ErrFirmware = errors.New("прошивка отвечает не так, как проверенная")
	parcel      = regexp.MustCompile(`^Result: Parcel\(([0-9a-f]{8})(?: ([0-9a-f]{8}))?\s`)
)

type Binder struct {
	mu   sync.Mutex
	good bool
	run  func(context.Context, ...string) (string, error)
}

func NewBinder() *Binder { return &Binder{run: service} }

func service(ctx context.Context, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "/system/bin/service", append([]string{"call", "audio"}, args...)...).Output()
	return string(out), err
}

func words(out string) (code, value int, err error) {
	m := parcel.FindStringSubmatch(strings.TrimSpace(out))
	if m == nil {
		return 0, 0, ErrFirmware
	}
	a, _ := strconv.ParseUint(m[1], 16, 32)
	if m[2] == "" {
		return int(a), 0, nil
	}
	b, _ := strconv.ParseUint(m[2], 16, 32)
	return int(a), int(b), nil
}

func (b *Binder) read(ctx context.Context, code string) (int, error) {
	out, err := b.run(ctx, code, "i32", music)
	if err != nil {
		return 0, err
	}
	state, v, err := words(out)
	if err != nil || state != 0 || v < 0 || v > Max {
		return 0, ErrFirmware
	}
	return v, nil
}

func (b *Binder) Get(ctx context.Context) (int, error) { return b.read(ctx, binderGet) }

func (b *Binder) Ready(ctx context.Context) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.good {
		return nil
	}
	top, err := b.read(ctx, binderMax)
	if err != nil {
		return err
	}
	low, err := b.read(ctx, binderMin)
	if err != nil {
		return err
	}
	if top != Max || low != 0 {
		return ErrFirmware
	}
	b.good = true
	return nil
}

func (b *Binder) Set(ctx context.Context, index int) error {
	if index < 0 || index > Max {
		return ErrRefused
	}
	out, err := b.run(ctx, binderSet, "i32", music, "i32", strconv.Itoa(index), "i32", "0", "s16", "com.android.shell")
	if err != nil {
		return err
	}
	state, _, err := words(out)
	if err != nil || state != 0 {
		return ErrRefused
	}
	return nil
}
