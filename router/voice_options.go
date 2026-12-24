package main

import (
	"jarvis-router/internal/options"
	"time"
)

func voiceStyle(c options.Config, now time.Time) string {
	s := ""
	if c.Guest.Enabled {
		s += "\nГостевой режим. Обращайся нейтрально, без фамильярности, брани, шуток о хозяине и упоминаний личных данных. Не повторяй грубости собеседника."
	}
	if c.Night.Active(now) {
		s += "\nНочной режим. Отвечай сдержанно и по возможности одной короткой фразой. Не обещай изменения громкости."
	} else if c.Speech.Enabled {
		switch c.Speech.Style {
		case "brief":
			s += "\nОтветь кратко, в одном или двух предложениях. Сохрани существенные оговорки."
		case "detailed":
			s += "\nЕсли вопрос требует пояснения, дай до четырёх коротких фраз с существенными оговорками."
		}
	}
	return s
}

// Pass only already sanitized model text. The original, not an altered alias,
// is used for the short anti-repetition history. Never insert profanity or a
// new markup/control string through the pronunciation map.
func spokenText(c options.Config, text string) string {
	if c.Pronunciation.Enabled {
		spoken := c.Speak(text)
		if spoken != text && sanitizeVoice(spoken) == spoken && !containsProfanity(spoken) {
			return spoken
		}
	}
	return text
}
