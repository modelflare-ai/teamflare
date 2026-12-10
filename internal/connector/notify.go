package connector

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/smtp"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Message is one alert. Title and Text are keyed by language ("en",
// "zh-CN"); each channel sends the language it is set to.
type Message struct {
	Event string            `json:"event"`
	Title map[string]string `json:"-"`
	Text  map[string]string `json:"-"`
	Link  string            `json:"link,omitempty"`
	Data  map[string]any    `json:"data,omitempty"`
}

func (m Message) in(lang string) (title, text string) {
	title, text = m.Title[lang], m.Text[lang]
	if title == "" {
		title = m.Title["en"]
	}
	if text == "" {
		text = m.Text["en"]
	}
	return title, text
}

// Send delivers an alert through a notification channel. admins are the
// addresses an email channel without its own recipients sends to.
func Send(ctx context.Context, c Connector, m Message, admins []string) error {
	lang := c.Get("language")
	title, text := m.in(lang)
	plain := title + "\n" + text
	if m.Link != "" {
		plain += "\n" + m.Link
	}
	switch c.Type {
	case "email":
		return sendEmail(ctx, c, title, plain, admins)
	case "webhook":
		return sendWebhook(ctx, c, m, title, text)
	case "slack":
		_, err := postRaw(ctx, c.Get("webhook_url"), nil, map[string]string{"text": "*" + title + "*\n" + text + linkLine(m.Link)})
		return err
	case "teams":
		body := []map[string]any{
			{"type": "TextBlock", "text": title, "weight": "Bolder", "size": "Medium", "wrap": true},
			{"type": "TextBlock", "text": text, "wrap": true},
		}
		card := map[string]any{"type": "AdaptiveCard", "version": "1.4", "body": body,
			"$schema": "http://adaptivecards.io/schemas/adaptive-card.json"}
		if m.Link != "" {
			card["actions"] = []map[string]string{{"type": "Action.OpenUrl", "title": "Teamflare", "url": m.Link}}
		}
		_, err := postRaw(ctx, c.Get("webhook_url"), nil, map[string]any{
			"type":        "message",
			"attachments": []map[string]any{{"contentType": "application/vnd.microsoft.card.adaptive", "content": card}},
		})
		return err
	case "feishu", "lark":
		payload := map[string]any{"msg_type": "text", "content": map[string]string{"text": plain}}
		if secret := c.Get("signing_secret"); secret != "" {
			ts := strconv.FormatInt(time.Now().Unix(), 10)
			mac := hmac.New(sha256.New, []byte(ts+"\n"+secret))
			payload["timestamp"] = ts
			payload["sign"] = base64.StdEncoding.EncodeToString(mac.Sum(nil))
		}
		return checkBotAnswer(postRaw(ctx, c.Get("webhook_url"), nil, payload))
	case "wecom":
		payload := map[string]any{"msgtype": "text", "text": map[string]string{"content": plain}}
		return checkBotAnswer(postRaw(ctx, c.Get("webhook_url"), nil, payload))
	case "dingtalk":
		target := c.Get("webhook_url")
		if secret := c.Get("signing_secret"); secret != "" {
			ts := strconv.FormatInt(time.Now().UnixMilli(), 10)
			mac := hmac.New(sha256.New, []byte(secret))
			mac.Write([]byte(ts + "\n" + secret))
			sep := "?"
			if strings.Contains(target, "?") {
				sep = "&"
			}
			target += sep + "timestamp=" + ts + "&sign=" + url.QueryEscape(base64.StdEncoding.EncodeToString(mac.Sum(nil)))
		}
		payload := map[string]any{"msgtype": "text", "text": map[string]string{"content": plain}}
		return checkBotAnswer(postRaw(ctx, target, nil, payload))
	}
	return fmt.Errorf("%s is not a notification channel", c.Type)
}

func linkLine(link string) string {
	if link == "" {
		return ""
	}
	return "\n" + link
}

// postRaw POSTs JSON and returns the answer body, whatever its type.
func postRaw(ctx context.Context, target string, header http.Header, payload any) ([]byte, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	return postBytes(ctx, target, header, body)
}

func postBytes(ctx context.Context, target string, header http.Header, body []byte) ([]byte, error) {
	u, err := url.Parse(target)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return nil, errors.New("the channel's URL is invalid")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	for k, v := range header {
		req.Header[k] = v
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	req.Header.Set("User-Agent", UserAgent)
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	answer, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode >= 300 {
		snippet := strings.TrimSpace(string(answer))
		if len(snippet) > 300 {
			snippet = snippet[:300]
		}
		return nil, &RemoteError{Status: resp.StatusCode, Body: snippet}
	}
	return answer, nil
}

// checkBotAnswer reads the error code chat bots return with HTTP 200.
func checkBotAnswer(answer []byte, err error) error {
	if err != nil {
		return err
	}
	var out struct {
		Code    *int   `json:"code"`
		Msg     string `json:"msg"`
		ErrCode *int   `json:"errcode"`
		ErrMsg  string `json:"errmsg"`
	}
	if json.Unmarshal(answer, &out) != nil {
		return nil
	}
	if out.Code != nil && *out.Code != 0 {
		return fmt.Errorf("the bot refused the message: %d %s", *out.Code, out.Msg)
	}
	if out.ErrCode != nil && *out.ErrCode != 0 {
		return fmt.Errorf("the bot refused the message: %d %s", *out.ErrCode, out.ErrMsg)
	}
	return nil
}

// sendWebhook POSTs the alert as JSON. With a signing secret it carries
// X-Teamflare-Signature: t=<unix seconds>,v1=<hex HMAC-SHA256 of
// "<t>.<body>">, so the receiver can check it came from this console.
func sendWebhook(ctx context.Context, c Connector, m Message, title, text string) error {
	body, err := json.Marshal(map[string]any{
		"event": m.Event, "title": title, "text": text, "link": m.Link, "data": m.Data,
		"sent_at": time.Now().UTC().Format(time.RFC3339),
	})
	if err != nil {
		return err
	}
	header := http.Header{}
	if secret := c.Get("signing_secret"); secret != "" {
		ts := strconv.FormatInt(time.Now().Unix(), 10)
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write([]byte(ts + "."))
		mac.Write(body)
		header.Set("X-Teamflare-Signature", "t="+ts+",v1="+hex.EncodeToString(mac.Sum(nil)))
	}
	_, err = postBytes(ctx, c.Get("url"), header, body)
	return err
}

// sendEmail sends a plain-text email over SMTP: implicit TLS on port 465,
// STARTTLS (required) on any other port.
func sendEmail(ctx context.Context, c Connector, subject, body string, admins []string) error {
	var to []string
	for _, addr := range strings.FieldsFunc(c.Get("to"), func(r rune) bool { return r == ',' || r == ';' || r == ' ' || r == '\n' }) {
		if strings.Contains(addr, "@") {
			to = append(to, addr)
		}
	}
	if len(to) == 0 {
		to = admins
	}
	if len(to) == 0 {
		return errors.New("no one to email: set recipients or give admins an email address")
	}
	host := c.Get("smtp_host")
	port := c.Get("smtp_port")
	from := c.Get("from")
	if strings.ContainsAny(from+subject, "\r\n") {
		return errors.New("the sender or subject contains a line break")
	}
	if BlockPrivateNetworks {
		if ips, err := net.DefaultResolver.LookupIP(ctx, "ip", host); err != nil || len(ips) == 0 || ips[0].IsPrivate() || ips[0].IsLoopback() {
			return errors.New("the SMTP server must be a public address")
		}
	}
	addr := net.JoinHostPort(host, port)
	dialer := &net.Dialer{Timeout: 15 * time.Second}
	var conn net.Conn
	var err error
	tlsConfig := &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}
	if port == "465" {
		conn, err = tls.DialWithDialer(dialer, "tcp", addr, tlsConfig)
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return fmt.Errorf("connecting to the SMTP server: %w", err)
	}
	_ = conn.SetDeadline(time.Now().Add(time.Minute))
	client, err := smtp.NewClient(conn, host)
	if err != nil {
		conn.Close()
		return err
	}
	defer client.Close()
	if port != "465" {
		if ok, _ := client.Extension("STARTTLS"); !ok {
			return errors.New("the SMTP server does not offer STARTTLS")
		}
		if err := client.StartTLS(tlsConfig); err != nil {
			return err
		}
	}
	if user := c.Get("smtp_username"); user != "" {
		if err := client.Auth(smtp.PlainAuth("", user, c.Get("smtp_password"), host)); err != nil {
			return fmt.Errorf("signing in to the SMTP server: %w", err)
		}
	}
	if err := client.Mail(from); err != nil {
		return err
	}
	for _, rcpt := range to {
		if err := client.Rcpt(rcpt); err != nil {
			return fmt.Errorf("the SMTP server refused %s: %w", rcpt, err)
		}
	}
	w, err := client.Data()
	if err != nil {
		return err
	}
	var msg strings.Builder
	msg.WriteString("From: " + from + "\r\n")
	msg.WriteString("To: " + strings.Join(to, ", ") + "\r\n")
	msg.WriteString("Subject: " + mime.QEncoding.Encode("utf-8", subject) + "\r\n")
	msg.WriteString("Date: " + time.Now().Format(time.RFC1123Z) + "\r\n")
	msg.WriteString("MIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: base64\r\n\r\n")
	encoded := base64.StdEncoding.EncodeToString([]byte(body))
	for len(encoded) > 76 {
		msg.WriteString(encoded[:76] + "\r\n")
		encoded = encoded[76:]
	}
	msg.WriteString(encoded + "\r\n")
	if _, err := w.Write([]byte(msg.String())); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return client.Quit()
}
