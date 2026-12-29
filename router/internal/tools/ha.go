package tools

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
)

type HAStatus struct {
	Enabled   bool   `json:"enabled"`
	OK        bool   `json:"ok"`
	Entities  int    `json:"entities"`
	Limit     int    `json:"limit"`
	LatencyMS *int64 `json:"latency_ms"`
}

type HAIntent struct {
	Action     string
	Entity     HAEntity
	Brightness int
	Delta      int
	Ambiguous  []HAEntity
}

type HomeAssistant struct {
	cfg       HAConfig
	http      *http.Client
	mu        sync.Mutex
	ok        bool
	latencyMS *int64
	lastProbe time.Time
	probing   bool
}

func NewHomeAssistant(cfg HAConfig, transport http.RoundTripper) *HomeAssistant {
	tr := transport
	if tr == nil {
		base := http.DefaultTransport.(*http.Transport).Clone()
		base.Proxy = nil
		base.MaxIdleConns = 4
		base.IdleConnTimeout = 15 * time.Second
		tr = base
	}
	return &HomeAssistant{
		cfg: cfg,
		http: &http.Client{
			Transport: tr,
			Timeout:   time.Duration(cfg.TimeoutMS) * time.Millisecond,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

func (h *HomeAssistant) Status() HAStatus {
	if h == nil || !h.cfg.Enabled {
		return HAStatus{Enabled: false}
	}
	h.mu.Lock()
	ok := h.ok
	var lat *int64
	if h.latencyMS != nil {
		v := *h.latencyMS
		lat = &v
	}
	h.mu.Unlock()
	return HAStatus{
		Enabled:   true,
		OK:        ok,
		Entities:  len(h.cfg.Entities),
		Limit:     h.cfg.MaxEntities,
		LatencyMS: lat,
	}
}

func (h *HomeAssistant) TriggerHealthCheck(ctx context.Context) {
	if h == nil || !h.cfg.Enabled || h.cfg.URL == "" {
		return
	}
	now := time.Now()
	h.mu.Lock()
	due := !h.probing && (h.lastProbe.IsZero() || now.Sub(h.lastProbe) >= 60*time.Second)
	if due {
		h.probing = true
	}
	h.mu.Unlock()
	if !due {
		return
	}
	go func() {
		defer func() {
			h.mu.Lock()
			h.probing = false
			h.lastProbe = time.Now()
			h.mu.Unlock()
		}()
		pctx, cancel := context.WithTimeout(ctx, time.Duration(h.cfg.TimeoutMS)*time.Millisecond)
		defer cancel()
		req, err := http.NewRequestWithContext(pctx, http.MethodGet, strings.TrimRight(h.cfg.URL, "/")+"/api/", nil)
		if err != nil {
			h.recordHealth(false, nil)
			return
		}
		if h.cfg.TokenFile != "" {
			tok, err := readSecretFile(h.cfg.TokenFile)
			if err != nil {
				h.recordHealth(false, nil)
				return
			}
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		start := time.Now()
		resp, err := h.http.Do(req)
		lat := time.Since(start).Milliseconds()
		if err != nil {
			h.recordHealth(false, &lat)
			return
		}
		defer resp.Body.Close()
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		h.recordHealth(resp.StatusCode >= 200 && resp.StatusCode < 300, &lat)
	}()
}

func (h *HomeAssistant) Handle(ctx context.Context, text string) (string, bool, error) {
	if h == nil || !h.cfg.Enabled {
		return "", false, nil
	}
	intent, matched := ParseHAPhrase(text, h.cfg.Entities)
	if !matched {
		return "", false, nil
	}
	if len(intent.Ambiguous) > 1 {
		names := make([]string, 0, len(intent.Ambiguous))
		for _, e := range intent.Ambiguous {
			if len(e.Names) > 0 {
				names = append(names, e.Names[0])
			}
		}
		if len(names) == 2 {
			return fmt.Sprintf("Уточните, что именно: %s или %s?", names[0], names[1]), true, nil
		}
		return fmt.Sprintf("Уточните устройство: %s?", strings.Join(names, ", ")), true, nil
	}
	if !slices.Contains(intent.Entity.Actions, intent.Action) {
		return fmt.Sprintf("Действие не поддерживается для %s.", intent.Entity.Names[0]), true, nil
	}
	if intent.Action == "brightness" && intent.Delta == 0 && intent.Brightness == 0 && !slices.Contains(intent.Entity.Actions, "off") {
		return fmt.Sprintf("Выключение не поддерживается для %s.", intent.Entity.Names[0]), true, nil
	}
	if err := h.callService(ctx, intent); err != nil {
		return "Не удалось выполнить команду умного дома.", true, err
	}
	return confirmHA(intent), true, nil
}

func haServiceForDomain(domain, action string) (string, bool) {
	switch domain {
	case "cover":
		switch action {
		case "on":
			return "open_cover", true
		case "off":
			return "close_cover", true
		case "toggle":
			return "toggle", true
		}
	case "vacuum":
		switch action {
		case "on":
			return "start", true
		case "off":
			return "return_to_base", true
		}
	case "scene", "script":
		if action == "on" {
			return "turn_on", true
		}
	case "climate":
		switch action {
		case "on":
			return "turn_on", true
		case "off":
			return "turn_off", true
		}
	case "light":
		switch action {
		case "on", "brightness":
			return "turn_on", true
		case "off":
			return "turn_off", true
		case "toggle":
			return "toggle", true
		}
	case "switch", "fan", "input_boolean", "humidifier", "media_player":
		switch action {
		case "on":
			return "turn_on", true
		case "off":
			return "turn_off", true
		case "toggle":
			return "toggle", true
		}
	}
	return "", false
}

func (h *HomeAssistant) callService(ctx context.Context, intent HAIntent) error {
	domain, _, ok := strings.Cut(intent.Entity.ID, ".")
	if !ok || domain == "" {
		return errors.New("ha_invalid_entity")
	}
	payload := map[string]any{"entity_id": intent.Entity.ID}
	service, allowed := haServiceForDomain(domain, intent.Action)
	if !allowed {
		return errors.New("ha_action_not_allowed")
	}
	if intent.Action == "brightness" {
		if intent.Delta != 0 {
			payload["brightness_step_pct"] = intent.Delta
		} else if intent.Brightness == 0 {
			if !slices.Contains(intent.Entity.Actions, "off") {
				return errors.New("ha_action_not_allowed")
			}
			service = "turn_off"
		} else {
			payload["brightness_pct"] = intent.Brightness
		}
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	endpoint := strings.TrimRight(h.cfg.URL, "/") + "/api/services/" + domain + "/" + service
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if h.cfg.TokenFile != "" {
		tok, err := readSecretFile(h.cfg.TokenFile)
		if err != nil {
			h.recordHealth(false, nil)
			return err
		}
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	start := time.Now()
	resp, err := h.http.Do(req)
	lat := time.Since(start).Milliseconds()
	if err != nil {
		h.recordHealth(false, &lat)
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		h.recordHealth(false, &lat)
		return fmt.Errorf("ha_http_%d", resp.StatusCode)
	}
	h.recordHealth(true, &lat)
	return nil
}

func (h *HomeAssistant) recordHealth(ok bool, latencyMS *int64) {
	h.mu.Lock()
	h.ok = ok
	if latencyMS != nil {
		v := *latencyMS
		h.latencyMS = &v
	}
	h.mu.Unlock()
}

func confirmHA(intent HAIntent) string {
	label := intent.Entity.Names[0]
	domain, _, _ := strings.Cut(intent.Entity.ID, ".")
	switch intent.Action {
	case "on":
		if domain == "cover" {
			return fmt.Sprintf("Открыл %s.", label)
		}
		return fmt.Sprintf("Включил %s.", label)
	case "off":
		if domain == "cover" {
			return fmt.Sprintf("Закрыл %s.", label)
		}
		return fmt.Sprintf("Выключил %s.", label)
	case "toggle":
		return fmt.Sprintf("Переключил %s.", label)
	case "brightness":
		if intent.Delta > 0 {
			return fmt.Sprintf("Сделал ярче: %s.", label)
		}
		if intent.Delta < 0 {
			return fmt.Sprintf("Приглушил %s.", label)
		}
		if intent.Brightness == 0 {
			return fmt.Sprintf("Выключил %s.", label)
		}
		return fmt.Sprintf("Поставил яркость %d процентов: %s.", intent.Brightness, label)
	default:
		return "Готово."
	}
}

func cleanRussianText(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, "ё", "е")
	var b strings.Builder
	b.Grow(len(s))
	lastSpace := true
	for _, r := range s {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
			lastSpace = false
		case r == '%':
			if !lastSpace {
				b.WriteRune(' ')
			}
			b.WriteString("процентов")
			lastSpace = false
		default:
			if !lastSpace {
				b.WriteRune(' ')
				lastSpace = true
			}
		}
	}
	return strings.TrimSpace(b.String())
}

var ruStopWords = map[string]bool{
	"джарвис": true, "пожалуйста": true, "можешь": true, "давай": true, "эй": true,
	"в": true, "во": true, "на": true, "у": true, "к": true, "по": true, "до": true,
	"сделай": true, "поставь": true, "установи": true, "задай": true, "чуть": true,
	"немного": true, "мне": true, "там": true, "тут": true, "сейчас": true,
	"процент": true, "процента": true, "процентов": true, "яркость": true, "яркости": true,
	"уровень": true, "дома": true,
}

var ruSuffixes = []string{
	"ами", "ями", "ого", "его", "ому", "ему", "ыми", "ими",
	"ой", "ей", "ую", "юю", "ах", "ях", "ов", "ев", "ом", "ем", "ам", "ям", "ия", "ие", "ий", "ый", "ая", "ое",
	"ы", "и", "а", "я", "у", "ю", "е", "о", "ь",
}

func stemRu(word string) string {
	r := []rune(word)
	if len(r) <= 3 {
		return word
	}
	for _, suf := range ruSuffixes {
		sr := []rune(suf)
		if len(r)-len(sr) >= 3 && strings.HasSuffix(word, suf) {
			return string(r[:len(r)-len(sr)])
		}
	}
	return word
}

func extractNumberPct(tokens []string) (int, bool, map[int]bool) {
	used := map[int]bool{}
	for i, tok := range tokens {
		if tok == "максимум" || tok == "полную" {
			used[i] = true
			return 100, true, used
		}
		if tok == "половину" || tok == "полсилы" {
			used[i] = true
			return 50, true, used
		}
		if tok == "минимум" {
			used[i] = true
			return 10, true, used
		}
		if n, err := strconv.Atoi(tok); err == nil && n >= 0 && n <= 100 {
			used[i] = true
			return n, true, used
		}
	}
	for i := 0; i < len(tokens); i++ {
		tok := tokens[i]
		if tok == "сто" {
			used[i] = true
			return 100, true, used
		}
		if val, ok := ruTeens[tok]; ok {
			used[i] = true
			return val, true, used
		}
		if val, ok := ruTens[tok]; ok {
			used[i] = true
			if i+1 < len(tokens) {
				if u, ok2 := ruDigitWords[tokens[i+1]]; ok2 && u > 0 {
					val += u
					used[i+1] = true
				}
			}
			return val, true, used
		}
		if val, ok := ruDigitWords[tok]; ok {
			if (i > 0 && tokens[i-1] == "на") || (i+1 < len(tokens) && strings.HasPrefix(tokens[i+1], "процент")) {
				used[i] = true
				return val, true, used
			}
		}
	}
	return 0, false, used
}

func ParseHAPhrase(text string, entities []HAEntity) (HAIntent, bool) {
	if len(entities) == 0 {
		return HAIntent{}, false
	}
	cleaned := cleanRussianText(text)
	if cleaned == "" {
		return HAIntent{}, false
	}
	tokens := strings.Fields(cleaned)
	action := ""
	brightSign := 0
	actionIdx := map[int]bool{}
	for i, tok := range tokens {
		switch tok {
		case "включи", "включить", "зажги", "зажечь", "открой", "открыть", "вруби":
			if action == "" {
				action = "on"
			}
			actionIdx[i] = true
		case "выключи", "выключить", "погаси", "погасить", "потуши", "потушить", "отключи", "отключить", "закрой", "закрыть", "выруби":
			if action == "" {
				action = "off"
			}
			actionIdx[i] = true
		case "переключи", "переключить":
			if action == "" {
				action = "toggle"
			}
			actionIdx[i] = true
		case "ярче", "поярче":
			action = "brightness"
			brightSign = 1
			actionIdx[i] = true
		case "тусклее", "потусклее", "приглуши", "приглушить", "потемнее":
			action = "brightness"
			brightSign = -1
			actionIdx[i] = true
		case "прибавь", "увеличь":
			if slices.Contains(tokens, "яркость") || slices.Contains(tokens, "яркости") {
				action = "brightness"
				brightSign = 1
				actionIdx[i] = true
			}
		case "убавь", "уменьши":
			if slices.Contains(tokens, "яркость") || slices.Contains(tokens, "яркости") {
				action = "brightness"
				brightSign = -1
				actionIdx[i] = true
			}
		}
	}
	pct, hasPct, pctIdx := extractNumberPct(tokens)
	hasBrightCue := hasPct && (slices.Contains(tokens, "процент") || slices.Contains(tokens, "процента") || slices.Contains(tokens, "процентов") || slices.Contains(tokens, "яркость") || slices.Contains(tokens, "яркости") || slices.Contains(tokens, "половину") || slices.Contains(tokens, "максимум") || slices.Contains(tokens, "минимум"))
	if hasBrightCue {
		action = "brightness"
	}
	if action == "" {
		return HAIntent{}, false
	}
	var targetStems []string
	for i, tok := range tokens {
		if actionIdx[i] || pctIdx[i] || ruStopWords[tok] {
			continue
		}
		targetStems = append(targetStems, stemRu(tok))
	}
	intent := HAIntent{Action: action}
	if action == "brightness" {
		if brightSign != 0 {
			step := 20
			if hasPct && pct > 0 {
				step = pct
			}
			intent.Delta = brightSign * step
		} else if hasPct {
			intent.Brightness = pct
		} else {
			return HAIntent{}, false
		}
	}
	if len(targetStems) == 0 {
		if action == "brightness" {
			var brightCaps []HAEntity
			for _, e := range entities {
				if slices.Contains(e.Actions, "brightness") {
					brightCaps = append(brightCaps, e)
				}
			}
			if len(brightCaps) == 1 {
				intent.Entity = brightCaps[0]
				return intent, true
			}
			if len(brightCaps) > 1 {
				intent.Ambiguous = brightCaps
				return intent, true
			}
		}
		return HAIntent{}, false
	}
	bestScore := 0
	var matches []HAEntity
	for _, e := range entities {
		score := scoreEntity(targetStems, e)
		if score == 0 {
			continue
		}
		if score > bestScore {
			bestScore = score
			matches = []HAEntity{e}
		} else if score == bestScore {
			matches = append(matches, e)
		}
	}
	if len(matches) == 0 {
		return HAIntent{}, false
	}
	if len(matches) == 1 {
		intent.Entity = matches[0]
		return intent, true
	}
	intent.Ambiguous = matches
	return intent, true
}

func entityStems(name string) []string {
	cleaned := cleanRussianText(name)
	var out []string
	for _, tok := range strings.Fields(cleaned) {
		if ruStopWords[tok] {
			continue
		}
		out = append(out, stemRu(tok))
	}
	return out
}

func stemMatch(a, b string) bool {
	if a == b {
		return true
	}
	if len([]rune(a)) >= 4 && len([]rune(b)) >= 4 {
		if strings.HasPrefix(a, b) || strings.HasPrefix(b, a) {
			return true
		}
	}
	return false
}

func scoreEntity(queryStems []string, e HAEntity) int {
	best := 0
	for _, name := range e.Names {
		estems := entityStems(name)
		if len(estems) == 0 {
			continue
		}
		matchedQuery := 0
		for _, qs := range queryStems {
			for _, es := range estems {
				if stemMatch(qs, es) {
					matchedQuery++
					break
				}
			}
		}
		if matchedQuery != len(queryStems) {
			continue
		}
		matchedEntity := 0
		for _, es := range estems {
			for _, qs := range queryStems {
				if stemMatch(qs, es) {
					matchedEntity++
					break
				}
			}
		}
		score := 0
		if matchedEntity == len(estems) && len(queryStems) == len(estems) {
			score = 100 + len(estems)
		} else {
			score = 50 + matchedQuery*10 - (len(estems) - matchedEntity)
		}
		if score > best {
			best = score
		}
	}
	return best
}
