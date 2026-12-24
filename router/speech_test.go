package main

import "testing"

func TestParsingAndSpeech(t *testing.T) {
	cases := []struct {
		name, input, want string
	}{
		{"ok", "[OK] Конечно, сэр.", "Конечно, сэр."},
		{"adv", " \n[ADV] Нужен глубокий анализ схемы.", ""},
		{"no_tag", "Примерно 12,5 километра.", "Примерно 12,5 километра."},
		{"empty", "", ""}, {"empty_ok", "[OK]  ", ""},
		{"adv_without_reason", "[ADV]", ""},
		{"adv_wrapped", "**[ADV]** служебная причина", ""},
		{"adv_broken", "[a\u200bdv не читать", ""},
		{"adv_nested", "[OK] Добрый день.\n[ADV] Скрытый текст", ""},
		{"bad_utf8", "\xff\xff", ""},
		{"markdown", "[OK] # Заголовок\n- **Очень** *важно*.\n2. __Проверить__ _сегодня_.", "Заголовок Очень важно. Проверить сегодня."},
		{"code", "На входе \x60x\x60.\n\x60\x60\x60go\nfmt.Print(5)\n\x60\x60\x60\nНа выходе 5.", "На входе x. На выходе 5."},
		{"code_cut", "До. \x60\x60\x60не озвучивать", "До."},
		{"links", "Есть [подробный ответ](https://example.test/a_(b)) и [заметка](https://example.test).", "Есть подробный ответ и заметка."},
		{"bare_url", "См. https://example.test/a?b=1. Ещё текст.", "См. Ещё текст."},
		{"actions", "*смеётся* Сэр, *тяжело вздыхает* вы правы 👨‍💻! 👏🏻 🇬🇧 ❤️", "Сэр, вы правы!"},
		{"emoji_only", "😆⭐️", ""},
		{"lists", "### Итого\n1) Да.\n2. Нет.\n* Пожалуй.\n[OK] Ещё раз.", "Итого Да. Нет. Пожалуй. Ещё раз."},
		{"numeric", "Пример — «3,14», № 7, −5 °C, -12, 12:45, 50%, 2–5 и 1.25!", "Пример — «3,14», № 7, −5 °C, -12, 12:45, 50%, 2–5 и 1.25!"},
		{"times", "2 * 3 = 6.", "2 умножить на 3 = 6."},
		{"control", "[OK]\n  Привет,\t  сэр!\r\n  Всё хорошо.", "Привет, сэр! Всё хорошо."},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			answer := sanitizeVoice(tc.input)
			if answer != tc.want {
				t.Fatal("unexpected sanitized output")
			}
		})
	}
}
