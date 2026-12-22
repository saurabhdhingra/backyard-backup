package notify

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// --- Simple text notification (kept for backward compatibility) ---

type SlackPayload struct {
	Text string `json:"text"`
}

func SendSlackNotification(webhookURL, message string) error {
	return post(webhookURL, SlackPayload{Text: message})
}

// --- Rich "bot" notifications via Block Kit ---

// BackupResult describes the outcome of a backup for notification.
type BackupResult struct {
	Success     bool
	Database    string        // e.g. "redis", "postgres"
	Storage     string        // e.g. "s3", "local"
	Destination string        // remote path / key
	SizeBytes   int64         // final artifact size
	Duration    time.Duration // how long it took
	Err         error         // set when Success is false
}

// SlackNotifier posts structured messages to a Slack Incoming Webhook. It reads
// as a bot in the channel (custom username + emoji) and uses Block Kit so the
// backup report is nicely formatted rather than a plain line of text.
type SlackNotifier struct {
	WebhookURL string
	Username   string
	IconEmoji  string
}

func NewSlackNotifier(webhookURL string) *SlackNotifier {
	return &SlackNotifier{
		WebhookURL: webhookURL,
		Username:   "Backyard Backup",
		IconEmoji:  ":floppy_disk:",
	}
}

// NotifyBackup sends a Block Kit summary of a backup run (success or failure).
func (n *SlackNotifier) NotifyBackup(r BackupResult) error {
	statusEmoji := ":white_check_mark:"
	statusText := "Backup succeeded"
	if !r.Success {
		statusEmoji = ":x:"
		statusText = "Backup failed"
	}

	fields := []map[string]string{
		mrkdwn("*Database*\n" + orNA(r.Database)),
		mrkdwn("*Storage*\n" + orNA(r.Storage)),
	}
	if r.Success {
		fields = append(fields,
			mrkdwn("*Size*\n"+humanSize(r.SizeBytes)),
			mrkdwn("*Duration*\n"+r.Duration.Round(time.Millisecond).String()),
		)
		if r.Destination != "" {
			fields = append(fields, mrkdwn("*Destination*\n`"+r.Destination+"`"))
		}
	} else if r.Err != nil {
		fields = append(fields, mrkdwn("*Error*\n```"+truncate(r.Err.Error(), 500)+"```"))
	}

	blocks := []map[string]any{
		{
			"type": "header",
			"text": map[string]any{"type": "plain_text", "text": fmt.Sprintf("%s %s", statusEmoji, statusText), "emoji": true},
		},
		{
			"type":   "section",
			"fields": fields,
		},
		{
			"type": "context",
			"elements": []map[string]any{
				{"type": "mrkdwn", "text": ":clock3: " + time.Now().Format("2006-01-02 15:04:05 MST")},
			},
		},
	}

	payload := map[string]any{
		"username":   n.Username,
		"icon_emoji": n.IconEmoji,
		"blocks":     blocks,
		// Fallback text for notifications/clients that don't render blocks.
		"text": fmt.Sprintf("%s %s (%s → %s)", statusEmoji, statusText, r.Database, r.Storage),
	}
	return post(n.WebhookURL, payload)
}

// --- helpers ---

func mrkdwn(text string) map[string]string {
	return map[string]string{"type": "mrkdwn", "text": text}
}

func orNA(s string) string {
	if s == "" {
		return "—"
	}
	return s
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

func humanSize(b int64) string {
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := int64(unit), 0
	for nn := b / unit; nn >= unit; nn /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(b)/float64(div), "KMGTPE"[exp])
}

func post(webhookURL string, payload any) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshaling payload: %w", err)
	}
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Post(webhookURL, "application/json", bytes.NewBuffer(data))
	if err != nil {
		return fmt.Errorf("sending request: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		buf := new(bytes.Buffer)
		buf.ReadFrom(resp.Body)
		return fmt.Errorf("slack returned status %d: %s", resp.StatusCode, buf.String())
	}
	return nil
}
