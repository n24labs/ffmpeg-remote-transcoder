package notify

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/smtp"
	"strings"
	"time"

	"ffmpeg-remote-transcoder/internal/config"
)

type emailChannel struct {
	mode       string
	format     string
	smtpAddr   string
	smtpHost   string
	mail       string
	password   string
	recipients []string
}

func newEmailChannel(cfg config.EmailConfig) (*emailChannel, error) {
	mode := strings.ToLower(strings.TrimSpace(cfg.Mode))
	if mode == "" {
		mode = ModeBatch
	}
	switch mode {
	case ModeBatch, ModePerTask:
	default:
		return nil, fmt.Errorf("invalid email mode %q", cfg.Mode)
	}
	format := strings.ToLower(strings.TrimSpace(cfg.Format))
	if format == "" {
		format = FormatMessage
	}
	switch format {
	case FormatMessage, FormatJSON:
	default:
		return nil, fmt.Errorf("invalid email format %q", cfg.Format)
	}
	addr, host, err := smtpAddress(cfg.SMTPServer)
	if err != nil {
		return nil, err
	}
	mail := strings.TrimSpace(cfg.Mail)
	if mail == "" {
		return nil, errors.New("email.mail is empty")
	}
	var recipients []string
	for _, r := range cfg.Recipient {
		if r = strings.TrimSpace(r); r != "" {
			recipients = append(recipients, r)
		}
	}
	if len(recipients) == 0 {
		return nil, errors.New("email.recipient is empty")
	}
	return &emailChannel{
		mode:       mode,
		format:     format,
		smtpAddr:   addr,
		smtpHost:   host,
		mail:       mail,
		password:   cfg.Password,
		recipients: recipients,
	}, nil
}

func (e *emailChannel) Name() string { return "email" }
func (e *emailChannel) Mode() string { return e.mode }

func (e *emailChannel) NotifyTask(ctx context.Context, n TaskNotification) error {
	if e.mode != ModePerTask {
		return nil
	}
	subject, body, contentType, err := renderTask(n, e.format)
	if err != nil {
		return err
	}
	return e.send(ctx, subject, body, contentType)
}

func (e *emailChannel) NotifyBatch(ctx context.Context, s BatchSummary) error {
	if e.mode != ModeBatch {
		return nil
	}
	subject, body, contentType, err := renderBatch(s, e.format)
	if err != nil {
		return err
	}
	return e.send(ctx, subject, body, contentType)
}

func (e *emailChannel) send(ctx context.Context, subject, body, contentType string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	deadline := time.Now().Add(30 * time.Second)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	port := ""
	if _, p, err := net.SplitHostPort(e.smtpAddr); err == nil {
		port = p
	}

	var (
		conn net.Conn
		err  error
	)
	if port == "465" {
		conn, err = tls.DialWithDialer(dialer, "tcp", e.smtpAddr, &tls.Config{
			ServerName: e.smtpHost,
			MinVersion: tls.VersionTLS12,
		})
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", e.smtpAddr)
	}
	if err != nil {
		return fmt.Errorf("connect SMTP server %s: %w", e.smtpAddr, err)
	}
	if err := conn.SetDeadline(deadline); err != nil {
		_ = conn.Close()
		return fmt.Errorf("set SMTP deadline: %w", err)
	}

	client, err := smtp.NewClient(conn, e.smtpHost)
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("SMTP handshake: %w", err)
	}
	defer client.Close()

	if port != "465" {
		if ok, _ := client.Extension("STARTTLS"); ok {
			if err := client.StartTLS(&tls.Config{
				ServerName: e.smtpHost,
				MinVersion: tls.VersionTLS12,
			}); err != nil {
				return fmt.Errorf("SMTP STARTTLS: %w", err)
			}
		}
	}
	if e.password != "" {
		if err := client.Auth(smtp.PlainAuth("", e.mail, e.password, e.smtpHost)); err != nil {
			return fmt.Errorf("SMTP auth: %w", err)
		}
	}
	if err := client.Mail(e.mail); err != nil {
		return fmt.Errorf("SMTP MAIL FROM: %w", err)
	}
	for _, rcpt := range e.recipients {
		if err := client.Rcpt(rcpt); err != nil {
			return fmt.Errorf("SMTP RCPT TO %s: %w", rcpt, err)
		}
	}
	w, err := client.Data()
	if err != nil {
		return fmt.Errorf("SMTP DATA: %w", err)
	}
	msg := buildEmailMessage(e.mail, e.recipients, subject, body, contentType)
	if _, err := w.Write(msg); err != nil {
		_ = w.Close()
		return fmt.Errorf("write email: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("send email: %w", err)
	}
	if err := client.Quit(); err != nil {
		return fmt.Errorf("SMTP QUIT: %w", err)
	}
	return nil
}

func smtpAddress(server string) (addr, host string, err error) {
	server = strings.TrimSpace(server)
	if server == "" {
		return "", "", errors.New("email.smtp_server is empty")
	}
	if h, p, err := net.SplitHostPort(server); err == nil {
		if h == "" || p == "" {
			return "", "", fmt.Errorf("invalid smtp_server %q", server)
		}
		return net.JoinHostPort(h, p), h, nil
	}
	h := strings.Trim(server, "[]")
	return net.JoinHostPort(h, "587"), h, nil
}

func buildEmailMessage(from string, recipients []string, subject, body, contentType string) []byte {
	var b bytes.Buffer
	fmt.Fprintf(&b, "From: %s\r\n", from)
	fmt.Fprintf(&b, "To: %s\r\n", strings.Join(recipients, ", "))
	fmt.Fprintf(&b, "Subject: %s\r\n", mime.QEncoding.Encode("utf-8", sanitizeHeader(subject)))
	fmt.Fprintf(&b, "Date: %s\r\n", time.Now().Format(time.RFC1123Z))
	b.WriteString("MIME-Version: 1.0\r\n")
	fmt.Fprintf(&b, "Content-Type: %s; charset=UTF-8\r\n", contentType)
	b.WriteString("Content-Transfer-Encoding: 8bit\r\n")
	b.WriteString("\r\n")
	body = normalizeCRLF(body)
	b.WriteString(body)
	if !strings.HasSuffix(body, "\r\n") {
		b.WriteString("\r\n")
	}
	return b.Bytes()
}

func normalizeCRLF(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return strings.ReplaceAll(s, "\n", "\r\n")
}
