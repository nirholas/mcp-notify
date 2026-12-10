package netguard

import (
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBlockedIP(t *testing.T) {
	blocked := []string{
		"127.0.0.1", "127.1.2.3", "::1", "0.0.0.0", "::",
		"10.0.0.1", "172.16.0.1", "172.31.255.255", "192.168.1.1",
		"169.254.169.254", "169.254.0.1", "fe80::1",
		"100.64.0.1", "198.18.0.1", "192.0.0.1", "240.0.0.1", "255.255.255.255",
		"224.0.0.1", "ff02::1",
		"fc00::1", "fd00:ec2::254",
		"::ffff:127.0.0.1", "::ffff:10.0.0.1", "::ffff:169.254.169.254",
		"64:ff9b::7f00:1", "2002:7f00:1::1",
	}
	for _, s := range blocked {
		assert.True(t, BlockedIP(net.ParseIP(s)), "%s must be blocked", s)
	}
	allowed := []string{"8.8.8.8", "1.1.1.1", "93.184.216.34", "172.32.0.1", "2606:4700:4700::1111", "64:ff9b::808:808"}
	for _, s := range allowed {
		assert.False(t, BlockedIP(net.ParseIP(s)), "%s must be allowed", s)
	}
}

func TestValidateURL(t *testing.T) {
	ok := []string{
		"https://example.com/hook",
		"http://example.com:8080/a?b=c",
		"https://hooks.slack.com/services/T0/B0/x",
		"https://8.8.8.8/hook",
	}
	for _, u := range ok {
		assert.NoError(t, ValidateURL(u), u)
	}
	bad := []string{
		"", "example.com/hook", "ftp://example.com/x", "file:///etc/passwd", "gopher://example.com",
		"javascript:alert(1)", "http://", "https:///path",
		"http://127.0.0.1/x", "http://localhost/x", "http://LOCALHOST:3000/x", "http://api.localhost/x",
		"http://[::1]/x", "http://169.254.169.254/latest/meta-data/", "http://10.1.2.3/x",
		"http://192.168.0.10/x", "http://0.0.0.0/x", "http://2130706433/x", "http://0x7f000001/x",
		"http://metadata.google.internal/computeMetadata/v1/", "https://user:pw@127.0.0.1/x",
	}
	for _, u := range bad {
		err := ValidateURL(u)
		require.Error(t, err, u)
		assert.True(t, errors.Is(err, ErrBlockedTarget), "%s: %v", u, err)
	}
}

func TestClientRefusesToDialAHostThatResolvesToALoopbackAddress(t *testing.T) {
	hit := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hit = true }))
	t.Cleanup(srv.Close)

	u, err := url.Parse(srv.URL)
	require.NoError(t, err)
	// "localhost" is a name that resolves to loopback, which is what a DNS
	// rebind does for an attacker's hostname: URL validation never sees the IP.
	target := "http://localhost:" + u.Port() + "/"

	_, err = New(5*time.Second, false).Get(target)
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrBlockedTarget), "dial must fail with ErrBlockedTarget, got %v", err)
	assert.False(t, hit)
}

func TestClientRefusesALiteralPrivateIPEvenWithoutURLValidation(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	t.Cleanup(srv.Close)
	_, err := New(5*time.Second, false).Get(srv.URL)
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrBlockedTarget), "got %v", err)
}

func TestClientAllowsPrivateTargetsOnlyWhenAsked(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	t.Cleanup(srv.Close)
	resp, err := New(5*time.Second, true).Get(srv.URL)
	require.NoError(t, err)
	resp.Body.Close()
	assert.Equal(t, http.StatusNoContent, resp.StatusCode)
}

func TestClientDoesNotRouteThroughAnEnvironmentProxy(t *testing.T) {
	c := New(time.Second, false)
	tr, ok := c.Transport.(*http.Transport)
	require.True(t, ok)
	assert.Nil(t, tr.Proxy, "a proxy would be dialled instead of the target and bypass the address check")
}

func TestClientRevalidatesEveryRedirectHopAndCapsTheirNumber(t *testing.T) {
	c := New(time.Second, false)
	require.NotNil(t, c.CheckRedirect)

	mk := func(raw string) *http.Request {
		r, err := http.NewRequest(http.MethodGet, raw, nil)
		require.NoError(t, err)
		return r
	}
	via := []*http.Request{mk("https://example.com/a")}
	assert.NoError(t, c.CheckRedirect(mk("https://example.org/b"), via))

	err := c.CheckRedirect(mk("http://169.254.169.254/latest/meta-data/"), via)
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrBlockedTarget), "got %v", err)

	err = c.CheckRedirect(mk("file:///etc/passwd"), via)
	require.Error(t, err)

	long := make([]*http.Request, maxRedirects)
	for i := range long {
		long[i] = mk("https://example.com/")
	}
	assert.Error(t, c.CheckRedirect(mk("https://example.com/next"), long))
}
