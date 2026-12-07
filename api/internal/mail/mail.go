// Package mail sends transactional mail: today only sign-in codes.
package mail

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

// Sender delivers one message.
type Sender interface {
	Send(ctx context.Context, to, subject, html, text string) error
}

// ResendEndpoint is the Resend send API.
const ResendEndpoint = "https://api.resend.com/emails"

// Resend sends through the Resend HTTP API.
type Resend struct {
	APIKey   string
	From     string
	Endpoint string // empty: ResendEndpoint
	Client   *http.Client
}

func (r Resend) Send(ctx context.Context, to, subject, html, text string) error {
	payload, _ := json.Marshal(map[string]any{
		"from": r.From, "to": []string{to}, "subject": subject, "html": html, "text": text,
	})
	endpoint := r.Endpoint
	if endpoint == "" {
		endpoint = ResendEndpoint
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+r.APIKey)
	req.Header.Set("Content-Type", "application/json")
	client := r.Client
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("resend: %s: %s", resp.Status, strings.TrimSpace(string(body)))
	}
	return nil
}

// Log writes each message to the log instead of sending it. Development only:
// it puts sign-in codes in the log.
type Log struct{ Logger *slog.Logger }

func (l Log) Send(_ context.Context, to, subject, _, text string) error {
	l.Logger.Info("mail (not sent, development mailer)", "to", to, "subject", subject, "text", text)
	return nil
}

// Capture keeps messages in memory, for tests.
type Capture struct{ Sent []Message }

// Message is one captured mail.
type Message struct{ To, Subject, HTML, Text string }

func (c *Capture) Send(_ context.Context, to, subject, html, text string) error {
	c.Sent = append(c.Sent, Message{to, subject, html, text})
	return nil
}

// CodeMessage is the sign-in code mail: the digits large, nothing to click.
func CodeMessage(code string) (subject, html, text string) {
	subject = "Your Bount.ing code: " + code
	html = `<div style="font-family:-apple-system,Segoe UI,Roboto,sans-serif;font-size:15px;color:#1d1d1f">
<p style="margin:0 0 14px">Your code to sign in to Bount.ing:</p>
<p style="font-size:32px;font-weight:700;letter-spacing:6px;margin:12px 0">` + code + `</p>
<p style="color:#6b6b70;font-size:13px">Type it on the screen where you asked for it. It expires in 10 minutes. If you did not ask for it, ignore this mail.</p>
</div>`
	text = "Your code to sign in to Bount.ing: " + code + "\n\nType it on the screen where you asked for it. " +
		"It expires in 10 minutes. If you did not ask for it, ignore this mail.\n"
	return
}
