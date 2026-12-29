package tools

import (
	"context"
	"fmt"
	"strings"
	"time"

	"jarvis-router/internal/notes"
)

type BriefingStatus struct {
	Enabled bool `json:"enabled"`
}

func resolveTimezone(tz string) *time.Location {
	if tz != "" {
		if loaded, err := time.LoadLocation(tz); err == nil {
			return loaded
		}
	}
	if loaded, err := time.LoadLocation("Europe/Moscow"); err == nil {
		return loaded
	}
	return time.FixedZone("MSK", 3*3600)
}

func ParseBriefingPhrase(text string) (string, bool) {
	cleaned := cleanRussianText(text)
	if cleaned == "" {
		return "", false
	}
	hasCue := strings.Contains(cleaned, "брифинг") || strings.Contains(cleaned, "сводк")
	if !hasCue {
		return "", false
	}
	switch {
	case strings.Contains(cleaned, "утр"):
		return "morning", true
	case strings.Contains(cleaned, "вечер"):
		return "evening", true
	default:
		return "auto", true
	}
}

func buildBriefing(ctx context.Context, period string, cfg BriefingConfig, now time.Time, store *notes.Store, srv *ServerOps, web *WebFetcher) string {
	loc := resolveTimezone(cfg.Timezone)
	local := now.In(loc)
	if period == "auto" {
		if local.Hour() < 15 {
			period = "morning"
		} else {
			period = "evening"
		}
	}
	var parts []string
	if period == "morning" {
		parts = append(parts, fmt.Sprintf("Доброе утро. Сейчас %02d:%02d.", local.Hour(), local.Minute()))
	} else {
		parts = append(parts, fmt.Sprintf("Добрый вечер. Сейчас %02d:%02d.", local.Hour(), local.Minute()))
	}
	if cfg.WeatherURL != "" && web != nil {
		if page, err := web.Fetch(ctx, cfg.WeatherURL); err == nil && page.Text != "" {
			line := page.Text
			if runes := []rune(line); len(runes) > 120 {
				line = string(runes[:120])
			}
			parts = append(parts, "Погода: "+line+".")
		}
	}
	if store != nil {
		if counts, err := store.Counts(ctx); err == nil {
			if counts.Reminders > 0 {
				items, _ := store.List(ctx, notes.KindReminder, 5)
				var lines []string
				nowUnix := now.Unix()
				for _, it := range items {
					label := it.Body
					if it.DueAt > 0 {
						dueLocal := time.Unix(it.DueAt, 0).In(loc)
						if it.DueAt <= nowUnix {
							label += fmt.Sprintf(" (просрочено, было на %02d:%02d)", dueLocal.Hour(), dueLocal.Minute())
						} else {
							label += fmt.Sprintf(" (на %02d:%02d)", dueLocal.Hour(), dueLocal.Minute())
						}
					}
					lines = append(lines, label)
				}
				if len(lines) > 0 {
					parts = append(parts, fmt.Sprintf("Напоминаний %d: %s.", counts.Reminders, strings.Join(lines, "; ")))
				}
			} else {
				parts = append(parts, "Активных напоминаний нет.")
			}
			if counts.Notes > 0 || counts.Shopping > 0 {
				parts = append(parts, fmt.Sprintf("В заметках %d записей, в списке покупок %d.", counts.Notes, counts.Shopping))
			}
		}
	}
	if srv != nil && srv.cfg.Enabled && srv.cfg.StatusURL != "" {
		if h, err := srv.FetchHealth(ctx); err == nil {
			if h.Status == "online" {
				parts = append(parts, "Серверы работают штатно.")
			} else {
				parts = append(parts, "У серверов есть предупреждения.")
			}
		} else {
			parts = append(parts, "Серверы сейчас не отвечают.")
		}
	}
	return strings.Join(parts, " ")
}
