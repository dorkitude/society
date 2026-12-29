package divine

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Card is a cleaned divination draw produced by github.com/alan-botts/divine.
type Card struct {
	Title    string `json:"title"`
	Deck     string `json:"deck"`
	Keywords string `json:"keywords,omitempty"`
	Body     string `json:"body"`
}

// Client wraps the alan-botts/divine CLI binary to inject genuine divinatory chaos.
type Client struct {
	BinPath string
}

// New locates the divine CLI binary (checking explicit path, ./bin/divine, and $PATH).
func New(binPath string) *Client {
	if binPath != "" {
		if _, err := os.Stat(binPath); err == nil {
			return &Client{BinPath: binPath}
		}
	}
	candidates := []string{
		"bin/divine",
		"./bin/divine",
	}
	if exe, err := os.Executable(); err == nil {
		candidates = append([]string{filepath.Join(filepath.Dir(exe), "divine")}, candidates...)
	}
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			return &Client{BinPath: c}
		}
	}
	if p, err := exec.LookPath("divine"); err == nil {
		return &Client{BinPath: p}
	}
	return &Client{}
}

// Available reports whether the divine binary was located.
func (c *Client) Available() bool {
	return c != nil && c.BinPath != ""
}

// Draw draws n cards from the specified deck (or all 23 decks when deck == "").
func (c *Client) Draw(ctx context.Context, n int, deck string) ([]Card, error) {
	if !c.Available() {
		return nil, fmt.Errorf("divine CLI binary not found (install github.com/alan-botts/divine)")
	}
	if n <= 0 {
		n = 1
	}
	tctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()

	args := []string{"draw", "-n", fmt.Sprintf("%d", n)}
	if strings.TrimSpace(deck) != "" {
		args = append(args, "--deck", strings.TrimSpace(deck))
	}
	cmd := exec.CommandContext(tctx, c.BinPath, args...)
	cmd.Env = append(os.Environ(), "NO_COLOR=1", "CLICOLOR=0")
	var out, stderr bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("divine draw failed: %w (%s)", err, strings.TrimSpace(stderr.String()))
	}
	return parseDivineOutput(out.String()), nil
}

// DrawDreamSpread draws 2 wild cards from the full 23-deck pool for nightly dream weaving.
func (c *Client) DrawDreamSpread(ctx context.Context) ([]Card, error) {
	return c.Draw(ctx, 2, "")
}

// DrawPsychedelicTrance draws a massive 7-card shamanic trance spread across mystic & chaotic decks
// (Tarot, I Ching, Elder Futhark Runes, Blake's Proverbs of Hell, Zen Koans, Geomancy, Ogham).
func (c *Client) DrawPsychedelicTrance(ctx context.Context) ([]Card, error) {
	spread := []struct {
		deck string
		n    int
	}{
		{"botts_tarot", 2},
		{"i_ching", 1},
		{"elder_futhark", 1},
		{"blake_proverbs_of_hell", 1},
		{"gateless_gate", 1},
		{"geomancy", 1},
	}
	var all []Card
	for _, s := range spread {
		cards, err := c.Draw(ctx, s.n, s.deck)
		if err != nil {
			continue
		}
		all = append(all, cards...)
	}
	if len(all) == 0 {
		return c.Draw(ctx, 6, "")
	}
	return all, nil
}

// DrawWorldOmen draws a single ambient synchronicity card for the society's daily chronicle.
func (c *Client) DrawWorldOmen(ctx context.Context) (Card, error) {
	cards, err := c.Draw(ctx, 1, "")
	if err != nil || len(cards) == 0 {
		return Card{}, fmt.Errorf("draw world omen: %w", err)
	}
	return cards[0], nil
}

// FormatCompact formats drawn cards concisely for LLM prompts & metadata.
func FormatCompact(cards []Card) string {
	var b strings.Builder
	for i, cd := range cards {
		if i > 0 {
			b.WriteString("\n")
		}
		fmt.Fprintf(&b, "%d. [%s] %s", i+1, cd.Deck, cd.Title)
		if cd.Keywords != "" {
			fmt.Fprintf(&b, " (%s)", cd.Keywords)
		}
		if cd.Body != "" {
			body := cd.Body
			if len(body) > 260 {
				body = body[:257] + "..."
			}
			fmt.Fprintf(&b, " — %s", body)
		}
	}
	return b.String()
}

var ansiRe = regexp.MustCompile(`\x1b\[[0-9;]*[a-zA-Z]`)

func parseDivineOutput(raw string) []Card {
	clean := ansiRe.ReplaceAllString(raw, "")
	// Cards are wrapped in ╭...╮ and ╰...╯ box frames
	blocks := strings.Split(clean, "╰")
	var cards []Card
	for _, blk := range blocks {
		if !strings.Contains(blk, "╭") {
			continue
		}
		var title, deck, keywords string
		var bodyLines []string
		pastRule := false
		for _, line := range strings.Split(blk, "\n") {
			// Strip outer box borders │ and whitespace
			t := strings.TrimSpace(line)
			if t == "" || strings.HasPrefix(t, "╭") || strings.HasPrefix(t, "─") {
				continue
			}
			t = strings.TrimPrefix(t, "│")
			t = strings.TrimSuffix(t, "│")
			t = strings.TrimSpace(t)
			if t == "" || strings.HasPrefix(t, "╔") || strings.HasPrefix(t, "╚") {
				continue
			}
			if strings.HasPrefix(t, "║") && strings.HasSuffix(t, "║") {
				t = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(t, "║"), "║"))
				if title == "" {
					title = t
				} else {
					title += " " + t
				}
				continue
			}
			if strings.HasPrefix(t, "────") {
				pastRule = true
				continue
			}
			if !pastRule {
				if strings.HasPrefix(t, "from ") && deck == "" {
					deck = strings.TrimPrefix(t, "from ")
					if idx := strings.Index(deck, " - by "); idx > 0 {
						deck = strings.TrimSpace(deck[:idx])
					}
					continue
				}
				if strings.Contains(t, " | ") && keywords == "" {
					keywords = t
					continue
				}
			} else {
				bodyLines = append(bodyLines, t)
			}
		}
		if title != "" {
			if deck == "" {
				deck = "Oracle Deck"
			}
			cards = append(cards, Card{
				Title:    title,
				Deck:     deck,
				Keywords: keywords,
				Body:     strings.Join(bodyLines, " "),
			})
		}
	}
	return cards
}
