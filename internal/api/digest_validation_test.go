package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nirholas/mcp-notify/pkg/types"
)

func subscriptionBody(digest string) string {
	return `{"name":"d","channels":[{"type":"email","config":{"email":"a@example.com","digest":"` + digest + `"}}]}`
}

func TestSubscribingWithAnUnknownDigestFrequencyIsRejected(t *testing.T) {
	f := newRouterFixture(t, false)

	for _, digest := range []string{"monthly", "Daily", "every hour"} {
		w := f.postJSON("/api/v1/subscriptions", "", subscriptionBody(digest))
		assert.Equal(t, http.StatusBadRequest, w.Code, "%q: %s", digest, w.Body.String())
		assert.Contains(t, w.Body.String(), "Digest", "the error names the field: %q", digest)
	}
}

func TestSubscribingWithEachDigestFrequencyIsAccepted(t *testing.T) {
	f := newRouterFixture(t, false)

	for _, digest := range []string{"", "immediate", "hourly", "daily", "weekly"} {
		w := f.postJSON("/api/v1/subscriptions", "", subscriptionBody(digest))
		assert.Equal(t, http.StatusCreated, w.Code, "%q: %s", digest, w.Body.String())
	}
}

func TestUpdatingASubscriptionToAnUnknownDigestFrequencyIsRejected(t *testing.T) {
	f := newRouterFixture(t, false)
	sub, key := f.createSub(t, "mine", types.ChannelRequest{
		Type:   types.ChannelEmail,
		Config: types.ChannelConfig{EmailAddress: "a@example.com", EmailDigest: types.DigestDaily},
	})

	r := httptest.NewRequest(http.MethodPut, "/api/v1/subscriptions/"+sub.ID.String(), strings.NewReader(subscriptionBody("monthly")))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-API-Key", key)
	w := httptest.NewRecorder()
	f.srv.Router().ServeHTTP(w, r)

	require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
}
