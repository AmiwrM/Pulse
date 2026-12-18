package notify

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

var brTagRE = regexp.MustCompile(`(?i)<br\s*/?>`)

type telegramHTMLToken struct {
	text     string
	tagName  string
	openTag  bool
	closeTag bool
}

type telegramOpenTag struct {
	name    string
	literal string
}

// SplitTelegramHTML splits an HTML-formatted message into chunks that fit
// Telegram's 4096-character limit. Open tags are closed at each chunk boundary
// and reopened in the next chunk so every message remains valid HTML.
func SplitTelegramHTML(text string, limit int) []string {
	if limit <= 0 {
		limit = 4000
	}
	if limit < 64 {
		limit = 64
	}
	if telegramUTF16Len(text) <= limit {
		return []string{text}
	}
	tokens := tokenizeTelegramHTML(text)
	var chunks []string
	var b strings.Builder
	curLen := 0
	var open []telegramOpenTag
	closeLen := 0

	closeAll := func() {
		for i := len(open) - 1; i >= 0; i-- {
			b.WriteString("</" + open[i].name + ">")
		}
	}
	reopenAll := func() {
		for _, tag := range open {
			b.WriteString(tag.literal)
		}
	}
	flush := func() {
		closeAll()
		chunk := b.String()
		if chunk != "" {
			chunks = append(chunks, chunk)
		}
		b.Reset()
		curLen = 0
		reopenAll()
		for _, tag := range open {
			curLen += telegramUTF16Len(tag.literal)
		}
	}
	for _, tok := range tokens {
		tokLen := telegramUTF16Len(tok.text)
		switch {
		case tok.openTag:
			extraClose := len(tok.tagName) + 3
			if curLen > 0 && curLen+tokLen+closeLen+extraClose > limit {
				flush()
			}
			b.WriteString(tok.text)
			curLen += tokLen
			open = append(open, telegramOpenTag{name: tok.tagName, literal: tok.text})
			closeLen += extraClose
		case tok.closeTag:
			if curLen+tokLen+closeLen > limit && curLen > 0 {
				flush()
			}
			b.WriteString(tok.text)
			curLen += tokLen
			for i := len(open) - 1; i >= 0; i-- {
				if open[i].name == tok.tagName {
					closeLen -= len(open[i].name) + 3
					open = append(open[:i], open[i+1:]...)
					break
				}
			}
		default:
			if curLen+tokLen+closeLen > limit && curLen > 0 {
				// If the current chunk only contains reopened tags, flushing
				// would loop forever; allow a small overrun for an atomic token.
				hasContent := b.Len() > openLiteralLength(open)
				if hasContent {
					flush()
				}
			}
			b.WriteString(tok.text)
			curLen += tokLen
		}
	}
	if b.Len() > 0 || len(chunks) == 0 {
		closeAll()
		chunk := b.String()
		if chunk != "" || len(chunks) == 0 {
			chunks = append(chunks, chunk)
		}
	}
	return chunks
}

func openLiteralLength(open []telegramOpenTag) int {
	n := 0
	for _, tag := range open {
		n += len(tag.literal)
	}
	return n
}

// telegramUTF16Len approximates Telegram's character counting (surrogate
// pairs count as two units), keeping chunks safely below the 4096 limit.
func telegramUTF16Len(s string) int {
	n := 0
	for _, r := range s {
		if r > 0xFFFF {
			n += 2
		} else {
			n++
		}
	}
	return n
}

func tokenizeTelegramHTML(text string) []telegramHTMLToken {
	tokens := make([]telegramHTMLToken, 0, len(text)/2)
	for i := 0; i < len(text); {
		if text[i] == '<' {
			if end := strings.IndexByte(text[i:], '>'); end > 1 {
				raw := text[i : i+end+1]
				if name, opening, closing, ok := parseTelegramTag(raw); ok {
					tokens = append(tokens, telegramHTMLToken{
						text: raw, tagName: name, openTag: opening, closeTag: closing,
					})
					i += end + 1
					continue
				}
			}
		}
		if text[i] == '&' {
			if end := strings.IndexByte(text[i:minInt(len(text), i+14)], ';'); end > 0 {
				entity := text[i : i+end+1]
				if isHTMLEntity(entity) {
					tokens = append(tokens, telegramHTMLToken{text: entity})
					i += end + 1
					continue
				}
			}
		}
		_, size := utf8.DecodeRuneInString(text[i:])
		if size <= 0 {
			size = 1
		}
		tokens = append(tokens, telegramHTMLToken{text: text[i : i+size]})
		i += size
	}
	return tokens
}

func parseTelegramTag(raw string) (name string, opening, closing, ok bool) {
	if len(raw) < 3 || raw[0] != '<' || raw[len(raw)-1] != '>' {
		return "", false, false, false
	}
	inner := strings.TrimSpace(raw[1 : len(raw)-1])
	if inner == "" {
		return "", false, false, false
	}
	if strings.HasPrefix(inner, "/") {
		closing = true
		inner = strings.TrimSpace(inner[1:])
	}
	if inner == "" || strings.HasPrefix(inner, "!") || strings.HasPrefix(inner, "?") {
		return "", false, false, false
	}
	if closing {
		return strings.ToLower(inner), false, true, validTagName(inner)
	}
	end := strings.IndexAny(inner, " \t\r\n/")
	if end < 0 {
		end = len(inner)
	}
	name = inner[:end]
	if !validTagName(name) {
		return "", false, false, false
	}
	if strings.HasSuffix(strings.TrimSpace(inner), "/") {
		// Self-closing tags have no body to keep open.
		return "", false, false, false
	}
	return strings.ToLower(name), true, false, true
}

func validTagName(name string) bool {
	if name == "" {
		return false
	}
	for _, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' {
			continue
		}
		return false
	}
	return true
}

func isHTMLEntity(value string) bool {
	if len(value) < 3 || value[0] != '&' || value[len(value)-1] != ';' {
		return false
	}
	body := value[1 : len(value)-1]
	if strings.HasPrefix(body, "#") {
		body = body[1:]
		if strings.HasPrefix(body, "x") || strings.HasPrefix(body, "X") {
			body = body[1:]
		}
		if body == "" {
			return false
		}
		for _, r := range body {
			if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')) {
				return false
			}
		}
		return true
	}
	for _, r := range body {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')) {
			return false
		}
	}
	return body != ""
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
