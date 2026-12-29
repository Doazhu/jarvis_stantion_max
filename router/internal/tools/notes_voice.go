package tools

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"jarvis-router/internal/notes"
)

type NotesStatus struct {
	Enabled   bool `json:"enabled"`
	Notes     int  `json:"notes,omitempty"`
	Shopping  int  `json:"shopping,omitempty"`
	Reminders int  `json:"reminders,omitempty"`
}

type NotesIntent struct {
	Op    string
	Kind  string
	Body  string
	DueAt int64
}

var (
	reInMinutes = regexp.MustCompile(`(?i)\bчерез\s+(\d{1,3})\s+минут[уы]?\b`)
	reInHours   = regexp.MustCompile(`(?i)\bчерез\s+(\d{1,2})\s+час(?:а|ов)?\b`)
	reAtTime    = regexp.MustCompile(`(?i)\bв\s+(\d{1,2})[:.](\d{2})\b`)
)

func stripLeadingWake(text string) string {
	s := strings.TrimSpace(text)
	low := strings.ToLower(s)
	for _, pref := range []string{"джарвис,", "джарвис ", "пожалуйста,", "пожалуйста "} {
		if strings.HasPrefix(low, pref) {
			s = strings.TrimSpace(s[len(pref):])
			low = strings.ToLower(s)
		}
	}
	return s
}

func cutPrefixFold(orig string, prefixes ...string) (string, bool) {
	low := strings.ToLower(orig)
	low = strings.ReplaceAll(low, "ё", "е")
	for _, p := range prefixes {
		if strings.HasPrefix(low, p) {
			rest := strings.TrimSpace(orig[len(p):])
			rest = strings.TrimLeft(rest, ":,—–- ")
			return strings.TrimSpace(rest), true
		}
	}
	return "", false
}

func parseDueAt(body string, now time.Time) int64 {
	if m := reInMinutes.FindStringSubmatch(body); len(m) == 2 {
		if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
			return now.Add(time.Duration(n) * time.Minute).Unix()
		}
	}
	if m := reInHours.FindStringSubmatch(body); len(m) == 2 {
		if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
			return now.Add(time.Duration(n) * time.Hour).Unix()
		}
	}
	if m := reAtTime.FindStringSubmatch(body); len(m) == 3 {
		h, err1 := strconv.Atoi(m[1])
		mn, err2 := strconv.Atoi(m[2])
		if err1 == nil && err2 == nil && h >= 0 && h <= 23 && mn >= 0 && mn <= 59 {
			t := time.Date(now.Year(), now.Month(), now.Day(), h, mn, 0, 0, now.Location())
			if !t.After(now) {
				t = t.Add(24 * time.Hour)
			}
			return t.Unix()
		}
	}
	return 0
}

func ParseNotesPhrase(text string, now time.Time) (NotesIntent, bool) {
	orig := stripLeadingWake(text)
	cleaned := cleanRussianText(orig)
	if cleaned == "" {
		return NotesIntent{}, false
	}
	switch cleaned {
	case "мои заметки", "прочитай заметки", "покажи заметки", "список заметок", "что в заметках", "заметки":
		return NotesIntent{Op: "list", Kind: notes.KindNote}, true
	case "очисти заметки", "удали все заметки":
		return NotesIntent{Op: "clear", Kind: notes.KindNote}, true
	case "список покупок", "мои покупки", "что в списке покупок", "прочитай список покупок", "покажи список покупок":
		return NotesIntent{Op: "list", Kind: notes.KindShopping}, true
	case "очисти список покупок", "удали все покупки", "очисти покупки":
		return NotesIntent{Op: "clear", Kind: notes.KindShopping}, true
	case "мои напоминания", "прочитай напоминания", "покажи напоминания", "список напоминаний", "какие напоминания", "напоминания":
		return NotesIntent{Op: "list", Kind: notes.KindReminder}, true
	case "очисти напоминания", "удали все напоминания":
		return NotesIntent{Op: "clear", Kind: notes.KindReminder}, true
	}

	if rest, ok := cutPrefixFold(orig, "убери из списка покупок ", "удали из списка покупок ", "удали из покупок ", "убери из покупок "); ok && rest != "" {
		return NotesIntent{Op: "delete", Kind: notes.KindShopping, Body: rest}, true
	}
	if rest, ok := cutPrefixFold(orig, "добавь в список покупок ", "запиши в список покупок ", "добавь в покупки ", "запиши в покупки ", "в список покупок ", "надо купить ", "купить "); ok && rest != "" {
		return NotesIntent{Op: "add", Kind: notes.KindShopping, Body: rest}, true
	}
	if rest, ok := cutPrefixFold(orig, "удали напоминание ", "убери напоминание "); ok && rest != "" {
		return NotesIntent{Op: "delete", Kind: notes.KindReminder, Body: rest}, true
	}
	if rest, ok := cutPrefixFold(orig, "сохрани напоминание ", "добавь напоминание ", "создай напоминание ", "запиши напоминание ", "напомни мне ", "напомни "); ok && rest != "" {
		return NotesIntent{Op: "add", Kind: notes.KindReminder, Body: rest, DueAt: parseDueAt(rest, now)}, true
	}
	if rest, ok := cutPrefixFold(orig, "удали заметку ", "убери заметку "); ok && rest != "" {
		return NotesIntent{Op: "delete", Kind: notes.KindNote, Body: rest}, true
	}
	if rest, ok := cutPrefixFold(orig, "запиши заметку ", "добавь заметку ", "создай заметку ", "сохрани заметку ", "новая заметка ", "запомни "); ok && rest != "" {
		return NotesIntent{Op: "add", Kind: notes.KindNote, Body: rest}, true
	}
	return NotesIntent{}, false
}

func runNotesIntent(ctx context.Context, st *notes.Store, intent NotesIntent) (string, error) {
	if st == nil {
		return "", ErrToolNotAllowed
	}
	switch intent.Op {
	case "add":
		it, err := st.Add(ctx, intent.Kind, intent.Body, intent.DueAt)
		if err != nil {
			if errors.Is(err, notes.ErrLimitReached) {
				return "Достигнут лимит записей. Удалите старые перед добавлением.", nil
			}
			if errors.Is(err, notes.ErrInvalidBody) {
				return "Запись слишком длинная или пустая.", nil
			}
			return "", err
		}
		switch intent.Kind {
		case notes.KindShopping:
			return fmt.Sprintf("Добавил в список покупок: %s.", it.Body), nil
		case notes.KindReminder:
			return fmt.Sprintf("Сохранил напоминание: %s.", it.Body), nil
		default:
			return fmt.Sprintf("Записал заметку: %s.", it.Body), nil
		}
	case "list":
		items, err := st.List(ctx, intent.Kind, 10)
		if err != nil {
			return "", err
		}
		if len(items) == 0 {
			switch intent.Kind {
			case notes.KindShopping:
				return "Список покупок пуст.", nil
			case notes.KindReminder:
				return "Напоминаний нет.", nil
			default:
				return "Заметок пока нет.", nil
			}
		}
		lines := make([]string, 0, len(items))
		for _, it := range items {
			lines = append(lines, it.Body)
		}
		switch intent.Kind {
		case notes.KindShopping:
			return "В списке покупок: " + strings.Join(lines, "; ") + ".", nil
		case notes.KindReminder:
			return "Напоминания: " + strings.Join(lines, "; ") + ".", nil
		default:
			return "Заметки: " + strings.Join(lines, "; ") + ".", nil
		}
	case "delete":
		it, err := st.DeleteByQuery(ctx, intent.Kind, intent.Body)
		if err != nil {
			if errors.Is(err, notes.ErrNotFound) {
				return "Такую запись не нашёл.", nil
			}
			return "", err
		}
		return fmt.Sprintf("Удалил: %s.", it.Body), nil
	case "clear":
		n, err := st.Clear(ctx, intent.Kind)
		if err != nil {
			return "", err
		}
		if n == 0 {
			return "Список уже пуст.", nil
		}
		return "Очистил список.", nil
	default:
		return "", ErrToolNotAllowed
	}
}
