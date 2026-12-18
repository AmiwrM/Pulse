package notify

import (
	"strings"
	"testing"
)

func TestSplitTelegramHTMLPreservesBalancedMarkup(t *testing.T) {
	text := "<b>" + strings.Repeat("سلام دنیا &amp; تست ", 80) + "</b>"
	chunks := SplitTelegramHTML(text, 100)
	if len(chunks) < 2 {
		t.Fatalf("expected multiple chunks, got %d", len(chunks))
	}
	var combined strings.Builder
	for i, chunk := range chunks {
		if telegramUTF16Len(chunk) > 100 {
			t.Fatalf("chunk %d exceeds limit: %d units", i, telegramUTF16Len(chunk))
		}
		if strings.Count(chunk, "<b>") != strings.Count(chunk, "</b>") {
			t.Fatalf("chunk %d has unbalanced tags: %q", i, chunk)
		}
		if !strings.HasPrefix(chunk, "<b>") {
			t.Fatalf("chunk %d lost reopened tag: %q", i, chunk)
		}
		combined.WriteString(strings.NewReplacer("<b>", "", "</b>", "").Replace(chunk))
	}
	want := strings.NewReplacer("<b>", "", "</b>", "").Replace(text)
	if combined.String() != want {
		t.Fatal("splitting changed or lost message content")
	}
}

func TestSplitTelegramHTMLCountsEmojiAsSurrogatePairs(t *testing.T) {
	chunks := SplitTelegramHTML(strings.Repeat("😀", 80), 100)
	if len(chunks) < 2 {
		t.Fatalf("emoji message was not split: %d chunk(s)", len(chunks))
	}
	for i, chunk := range chunks {
		if telegramUTF16Len(chunk) > 100 {
			t.Fatalf("emoji chunk %d exceeds unit limit: %d", i, telegramUTF16Len(chunk))
		}
	}
	if got := strings.Join(chunks, ""); got != strings.Repeat("😀", 80) {
		t.Fatal("emoji splitting lost content")
	}
}

func TestSplitTelegramHTMLKeepsShortMessageAndEntities(t *testing.T) {
	short := "<i>hello</i>"
	chunks := SplitTelegramHTML(short, 4000)
	if len(chunks) != 1 || chunks[0] != short {
		t.Fatalf("short message should be unchanged: %v", chunks)
	}
	long := "<code>" + strings.Repeat("&lt;tag&gt;", 60) + "</code>"
	for _, chunk := range SplitTelegramHTML(long, 120) {
		if strings.Contains(chunk, "&l") && !strings.Contains(chunk, "&lt;") {
			t.Fatalf("entity was split across chunks: %q", chunk)
		}
		if !strings.Contains(chunk, "&lt;") && strings.Contains(chunk, "tag&gt;") {
			t.Fatalf("entity was broken: %q", chunk)
		}
	}
}
