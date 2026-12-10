package notifier

import (
	"errors"
	"fmt"
	"strings"

	"github.com/nirholas/mcp-notify/pkg/types"
)

// ErrChannelDisabled means a channel type exists but the operator has not
// switched it on for this server. It is also an ErrNoSender, because a disabled
// channel is exactly one with no sender registered.
var ErrChannelDisabled = errors.New("channel type is disabled on this server")

// DisabledChannelError tells a subscriber or an operator which channel type
// the server cannot deliver and the setting that turns it on.
type DisabledChannelError struct {
	Type    types.ChannelType
	Setting string
}

func (e *DisabledChannelError) Error() string {
	msg := fmt.Sprintf("%s notifications are disabled on this server: set %s (environment variable %s) to true",
		e.Type, e.Setting, envNameFor(e.Setting))
	if e.Type == types.ChannelEmail {
		msg += " and configure notifications.email.smtp"
	}
	return msg
}

// Is makes a disabled channel match both ErrChannelDisabled and ErrNoSender.
func (e *DisabledChannelError) Is(target error) bool {
	return target == ErrChannelDisabled || target == ErrNoSender
}

// channelSettings maps the channel types an operator can switch off to the
// setting that switches them on. Telegram and Teams have no switch: their
// senders are always registered.
var channelSettings = map[types.ChannelType]string{
	types.ChannelEmail:   "notifications.email.enabled",
	types.ChannelDiscord: "notifications.discord.enabled",
	types.ChannelSlack:   "notifications.slack.enabled",
	types.ChannelWebhook: "notifications.webhook.enabled",
}

// channelSetting returns the setting that enables a channel type, or "" when
// the type has none.
func channelSetting(t types.ChannelType) string {
	return channelSettings[t]
}

// envNameFor is the environment variable for a config key, by the daemon's
// naming rule: MCP_WATCH_ plus the key path in upper case with dots as
// underscores.
func envNameFor(key string) string {
	return "MCP_WATCH_" + strings.ToUpper(strings.ReplaceAll(key, ".", "_"))
}

// CheckChannel reports whether the server can deliver to a channel type. A
// type an operator has not enabled returns a *DisabledChannelError naming the
// setting. A type that is not a delivery channel at all (rss is a feed) or is
// unknown returns a plain error.
func (d *Dispatcher) CheckChannel(channelType types.ChannelType) error {
	d.mu.RLock()
	_, registered := d.senders[channelType]
	d.mu.RUnlock()
	if registered {
		return nil
	}
	if setting := channelSetting(channelType); setting != "" {
		return &DisabledChannelError{Type: channelType, Setting: setting}
	}
	return fmt.Errorf("%w: %s is not a channel the server can deliver to", ErrNoSender, channelType)
}
