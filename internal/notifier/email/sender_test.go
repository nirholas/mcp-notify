package email_test

import (
	"context"
	"mime"
	"mime/multipart"
	"net/mail"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nirholas/mcp-notify/internal/notifier/email"
	"github.com/nirholas/mcp-notify/pkg/types"
	"github.com/nirholas/mcp-notify/test/helpers"
)

func newSender(t *testing.T) (*email.Sender, *helpers.SMTPServer) {
	t.Helper()
	smtp := helpers.StartSMTP(t)
	sender, err := email.NewSender(email.Config{SMTPHost: smtp.Host, SMTPPort: smtp.Port, FromAddress: "notify@example.com"})
	require.NoError(t, err)
	return sender, smtp
}

func change(name, description string) types.Change {
	return types.Change{
		ID:         uuid.New(),
		ServerName: name,
		ChangeType: types.ChangeTypeNew,
		NewVersion: "1.0.0",
		Server:     &types.Server{Name: name, Description: description},
		DetectedAt: time.Now().UTC(),
	}
}

// bodies decodes every text part of a received message.
func bodies(t *testing.T, raw string) (subject string, parts []string) {
	t.Helper()
	msg, err := mail.ReadMessage(strings.NewReader(raw))
	require.NoError(t, err)
	subject, err = new(mime.WordDecoder).DecodeHeader(msg.Header.Get("Subject"))
	require.NoError(t, err)
	_, params, err := mime.ParseMediaType(msg.Header.Get("Content-Type"))
	require.NoError(t, err)
	mr := multipart.NewReader(msg.Body, params["boundary"])
	for {
		part, err := mr.NextPart()
		if err != nil {
			break
		}
		var sb strings.Builder
		buf := make([]byte, 4096)
		for {
			n, rerr := part.Read(buf)
			sb.Write(buf[:n])
			if rerr != nil {
				break
			}
		}
		parts = append(parts, sb.String())
	}
	return subject, parts
}

func TestDigestRendersEveryChangeInBothFormats(t *testing.T) {
	sender, smtp := newSender(t)
	long := strings.Repeat("a very long description ", 12)

	err := sender.SendDigest(context.Background(), "reader@example.com",
		[]types.Change{change("io.example/alpha", "Short one"), change("io.example/beta", long)}, types.DigestDaily)

	require.NoError(t, err, "the digest templates must render")
	msgs := smtp.Messages()
	require.Len(t, msgs, 1)
	assert.Equal(t, []string{"reader@example.com"}, msgs[0].To)
	subject, parts := bodies(t, msgs[0].Data)
	assert.Contains(t, subject, "2 changes")
	require.Len(t, parts, 2, "plain text and HTML alternatives")
	for _, body := range parts {
		assert.Contains(t, body, "io.example/alpha")
		assert.Contains(t, body, "io.example/beta")
	}
	assert.NotContains(t, parts[1], long, "a long description is shortened in the HTML digest")
	assert.Contains(t, parts[1], "...")
}

func TestSingleChangeEmailIsDelivered(t *testing.T) {
	sender, smtp := newSender(t)

	err := sender.Send(context.Background(),
		&types.Channel{Type: types.ChannelEmail, Config: types.ChannelConfig{EmailAddress: "reader@example.com"}},
		func() *types.Change { c := change("io.example/alpha", "Short one"); return &c }())

	require.NoError(t, err)
	msgs := smtp.Messages()
	require.Len(t, msgs, 1)
	_, parts := bodies(t, msgs[0].Data)
	require.NotEmpty(t, parts)
	assert.Contains(t, parts[0], "io.example/alpha")
}
