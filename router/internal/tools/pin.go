package tools

import (
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"fmt"
	"math/big"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	ErrPINLocked  = errors.New("pin_locked")
	ErrPINExpired = errors.New("pin_expired")
	ErrPINNone    = errors.New("pin_not_pending")
	ErrPINInvalid = errors.New("pin_invalid")
)

type PINStatus struct {
	Mode        string `json:"mode"`
	Pending     bool   `json:"pending"`
	Action      string `json:"action,omitempty"`
	Code        string `json:"code,omitempty"`
	ExpiresAt   int64  `json:"expires_at,omitempty"`
	LockedUntil *int64 `json:"locked_until"`
}

type PINManager struct {
	mu          sync.Mutex
	mode        string
	ttl         time.Duration
	maxAttempts int
	lockDur     time.Duration
	now         func() time.Time
	gen         func() (string, error)

	pending     bool
	action      string
	code        string
	expiresAt   time.Time
	failures    int
	lockedUntil time.Time
}

func NewPINManager(cfg PINConfig) *PINManager {
	mode := cfg.Mode
	if mode != "spoken" {
		mode = "panel"
	}
	ttl := time.Duration(cfg.TTLS) * time.Second
	if ttl <= 0 {
		ttl = 90 * time.Second
	}
	attempts := cfg.Attempts
	if attempts <= 0 {
		attempts = 3
	}
	lockDur := time.Duration(cfg.LockS) * time.Second
	if lockDur <= 0 {
		lockDur = 900 * time.Second
	}
	return &PINManager{
		mode:        mode,
		ttl:         ttl,
		maxAttempts: attempts,
		lockDur:     lockDur,
		now:         time.Now,
		gen:         randomThreeDigits,
	}
}

func randomThreeDigits() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%03d", n.Int64()), nil
}

func (p *PINManager) Mode() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.mode
}

func (p *PINManager) IsPending() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.cleanupLocked(p.now())
	return p.pending
}

func (p *PINManager) cleanupLocked(now time.Time) {
	if p.pending && !now.Before(p.expiresAt) {
		p.clearChallengeLocked()
	}
	if !p.lockedUntil.IsZero() && !now.Before(p.lockedUntil) {
		p.lockedUntil = time.Time{}
		p.failures = 0
	}
}

func (p *PINManager) clearChallengeLocked() {
	p.pending = false
	p.action = ""
	p.code = ""
	p.expiresAt = time.Time{}
}

func (p *PINManager) Reconfigure(cfg PINConfig) {
	p.mu.Lock()
	defer p.mu.Unlock()
	mode := cfg.Mode
	if mode != "spoken" {
		mode = "panel"
	}
	ttl := time.Duration(cfg.TTLS) * time.Second
	if ttl <= 0 {
		ttl = 90 * time.Second
	}
	attempts := cfg.Attempts
	if attempts <= 0 {
		attempts = 3
	}
	lockDur := time.Duration(cfg.LockS) * time.Second
	if lockDur <= 0 {
		lockDur = 900 * time.Second
	}
	p.mode = mode
	p.ttl = ttl
	p.maxAttempts = attempts
	p.lockDur = lockDur
}

func (p *PINManager) Request(action string) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := p.now()
	p.cleanupLocked(now)
	if !p.lockedUntil.IsZero() && now.Before(p.lockedUntil) {
		return "", ErrPINLocked
	}
	code, err := p.gen()
	if err != nil || len(code) != 3 {
		return "", errors.New("pin_gen_failed")
	}
	p.pending = true
	p.action = action
	p.code = code
	p.expiresAt = now.Add(p.ttl)
	if p.mode == "spoken" {
		return code, nil
	}
	return "", nil
}

func (p *PINManager) Verify(input string) (string, int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := p.now()
	if !p.lockedUntil.IsZero() && now.Before(p.lockedUntil) {
		return "", 0, ErrPINLocked
	}
	if !p.lockedUntil.IsZero() && !now.Before(p.lockedUntil) {
		p.lockedUntil = time.Time{}
		p.failures = 0
	}
	if !p.pending {
		return "", 0, ErrPINNone
	}
	if !now.Before(p.expiresAt) {
		p.clearChallengeLocked()
		return "", 0, ErrPINExpired
	}
	norm := normalizeThreeDigits(input)
	expected := p.code
	match := len(norm) == 3 && len(expected) == 3 && subtle.ConstantTimeCompare([]byte(norm), []byte(expected)) == 1
	if match {
		act := p.action
		p.clearChallengeLocked()
		p.failures = 0
		return act, 0, nil
	}
	p.failures++
	rem := p.maxAttempts - p.failures
	if rem <= 0 {
		p.clearChallengeLocked()
		p.lockedUntil = now.Add(p.lockDur)
		return "", 0, ErrPINLocked
	}
	return "", rem, ErrPINInvalid
}

func (p *PINManager) Status() PINStatus {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := p.now()
	p.cleanupLocked(now)
	st := PINStatus{
		Mode:    p.mode,
		Pending: p.pending,
	}
	if p.pending {
		st.Action = p.action
		st.ExpiresAt = p.expiresAt.Unix()
		if p.mode == "panel" {
			st.Code = p.code
		}
	}
	if !p.lockedUntil.IsZero() && now.Before(p.lockedUntil) {
		u := p.lockedUntil.Unix()
		st.LockedUntil = &u
	}
	return st
}

func normalizeThreeDigits(s string) string {
	var digits strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			digits.WriteRune(r)
		}
	}
	if digits.Len() == 3 {
		return digits.String()
	}
	return ""
}

var ruDigitWords = map[string]int{
	"ноль": 0, "нуль": 0, "один": 1, "одна": 1, "единица": 1, "два": 2, "две": 2,
	"три": 3, "четыре": 4, "пять": 5, "шесть": 6, "семь": 7, "восемь": 8, "девять": 9,
}

var ruHundreds = map[string]int{
	"сто": 100, "двести": 200, "триста": 300, "четыреста": 400, "пятьсот": 500,
	"шестьсот": 600, "семьсот": 700, "восемьсот": 800, "девятьсот": 900,
}

var ruTeens = map[string]int{
	"десять": 10, "одиннадцать": 11, "двенадцать": 12, "тринадцать": 13, "четырнадцать": 14,
	"пятнадцать": 15, "шестнадцать": 16, "семнадцать": 17, "восемнадцать": 18, "девятнадцать": 19,
}

var ruTens = map[string]int{
	"двадцать": 20, "тридцать": 30, "сорок": 40, "пятьдесят": 50,
	"шестьдесят": 60, "семьдесят": 70, "восемьдесят": 80, "девяносто": 90,
}

func ParseSpokenPIN(text string) (string, bool) {
	cleaned := cleanRussianText(text)
	if cleaned == "" {
		return "", false
	}
	tokens := strings.Fields(cleaned)
	var filtered []string
	for _, tok := range tokens {
		switch tok {
		case "джарвис", "код", "пин", "пинкод", "подтверди", "подтвердить", "подтверждаю", "пароль", "перезапуск":
			continue
		default:
			filtered = append(filtered, tok)
		}
	}
	if len(filtered) == 0 {
		return "", false
	}
	var rawDigits strings.Builder
	allDigitTokens := true
	for _, tok := range filtered {
		if n, err := strconv.Atoi(tok); err == nil && n >= 0 {
			rawDigits.WriteString(tok)
		} else if d, ok := ruDigitWords[tok]; ok {
			rawDigits.WriteString(strconv.Itoa(d))
		} else {
			allDigitTokens = false
			break
		}
	}
	if allDigitTokens && rawDigits.Len() == 3 {
		return rawDigits.String(), true
	}
	if len(filtered) <= 3 {
		total := 0
		hasHundred := false
		okAll := true
		for _, tok := range filtered {
			if h, ok := ruHundreds[tok]; ok && !hasHundred {
				total += h
				hasHundred = true
			} else if t, ok := ruTens[tok]; ok {
				total += t
			} else if tn, ok := ruTeens[tok]; ok {
				total += tn
			} else if d, ok := ruDigitWords[tok]; ok {
				total += d
			} else {
				okAll = false
				break
			}
		}
		if okAll && hasHundred && total >= 100 && total <= 999 {
			return fmt.Sprintf("%03d", total), true
		}
	}
	return "", false
}

func spacedDigits(code string) string {
	if len(code) != 3 {
		return code
	}
	return string(code[0]) + " " + string(code[1]) + " " + string(code[2])
}
