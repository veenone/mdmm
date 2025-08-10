package ui

import (
	"fmt"
	"strings"
	"time"

	"msbuild-manager/internal/utils"
)

// ProgressReporter interface for download progress reporting.
type ProgressReporter interface {
	Report(downloaded, total int64)
	Done()
}

// ConsoleProgressReporter implements progress reporting to console with colors.
type ConsoleProgressReporter struct {
	ui        *UI
	startTime time.Time
	lastPrint time.Time
}

// NewConsoleProgressReporter creates a new console progress reporter.
func NewConsoleProgressReporter() *ConsoleProgressReporter {
	return &ConsoleProgressReporter{
		ui:        NewUI(),
		startTime: time.Now(),
		lastPrint: time.Now(),
	}
}

// Report updates the progress display.
func (p *ConsoleProgressReporter) Report(downloaded, total int64) {
	now := time.Now()
	// Only update every 200ms to avoid spam but be more responsive
	if now.Sub(p.lastPrint) < 200*time.Millisecond && downloaded < total {
		return
	}
	p.lastPrint = now

	if total > 0 {
		percent := float64(downloaded) / float64(total) * 100
		elapsed := now.Sub(p.startTime)

		// Create a visual progress bar
		barWidth := 30
		filled := int(percent * float64(barWidth) / 100)
		bar := strings.Repeat("█", filled) + strings.Repeat("░", barWidth-filled)

		// Color the progress bar based on completion
		var barColor string
		if percent < 30 {
			barColor = ColorRed
		} else if percent < 70 {
			barColor = ColorYellow
		} else {
			barColor = ColorGreen
		}

		if downloaded > 0 && elapsed > time.Second {
			speed := float64(downloaded) / elapsed.Seconds()
			estimatedTotal := time.Duration(float64(total) / speed * float64(time.Second))
			remaining := estimatedTotal - elapsed

			fmt.Printf("\r%s[%s]%s %s%.1f%%%s (%s / %s) %s⚡ %s/s%s %sETA: %v%s",
				p.ui.Colorize(ColorCyan, ""),
				p.ui.Colorize(barColor, bar),
				ColorReset,
				p.ui.Colorize(ColorBold, ""),
				percent,
				ColorReset,
				p.ui.Colorize(ColorBlue, utils.FormatBytes(downloaded)),
				p.ui.Colorize(ColorBlue, utils.FormatBytes(total)),
				p.ui.Colorize(ColorGreen, ""),
				p.ui.Colorize(ColorGreen, utils.FormatBytes(int64(speed))),
				ColorReset,
				p.ui.Colorize(ColorPurple, ""),
				remaining.Round(time.Second),
				ColorReset)
		} else {
			fmt.Printf("\r%s[%s]%s %s%.1f%%%s (%s / %s)",
				p.ui.Colorize(ColorCyan, ""),
				p.ui.Colorize(barColor, bar),
				ColorReset,
				p.ui.Colorize(ColorBold, ""),
				percent,
				ColorReset,
				p.ui.Colorize(ColorBlue, utils.FormatBytes(downloaded)),
				p.ui.Colorize(ColorBlue, utils.FormatBytes(total)))
		}
	} else {
		// Unknown total size
		spinner := []string{"♛", "♙", "♹", "♸", "♼", "♴", "♦", "♧", "♇", "♏"}
		spinnerPos := int(now.UnixNano()/100000000) % len(spinner)
		fmt.Printf("\r%s%s%s Downloaded: %s",
			p.ui.Colorize(ColorCyan, spinner[spinnerPos]),
			ColorReset,
			" ",
			p.ui.Colorize(ColorBlue, utils.FormatBytes(downloaded)))
	}
}

// Done indicates that the progress is complete.
func (p *ConsoleProgressReporter) Done() {
	fmt.Printf("\r%s✓ Download completed!%s\n", p.ui.Colorize(ColorGreen, ""), ColorReset)
}