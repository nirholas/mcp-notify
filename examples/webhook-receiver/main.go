// Command webhook-receiver is a minimal receiver for mcp-notify webhook
// notifications. It verifies the X-Signature-256 HMAC that mcp-notify adds when
// a webhook channel has a secret, then prints one line per event.
//
//	WEBHOOK_SECRET=change-me go run ./examples/webhook-receiver --addr :9000
//
// Point a subscription's webhook channel at http://<host>:9000/ with the same
// secret and every new, updated or removed server shows up in this terminal.
package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"

	"github.com/nirholas/mcp-notify/internal/notifier/webhook"
)

func main() {
	addr := flag.String("addr", ":9000", "address to listen on")
	flag.Parse()

	secret := os.Getenv("WEBHOOK_SECRET")
	if secret == "" {
		log.Fatal("set WEBHOOK_SECRET to the secret configured on the webhook channel")
	}

	log.Printf("listening on %s", *addr)
	log.Fatal(http.ListenAndServe(*addr, handler(secret, os.Stdout)))
}

// handler returns an http.Handler that accepts signed mcp-notify webhooks and
// writes a one-line summary of each event to out.
func handler(secret string, out io.Writer) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST only", http.StatusMethodNotAllowed)
			return
		}

		body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		if err != nil {
			http.Error(w, "cannot read body", http.StatusBadRequest)
			return
		}

		if !validSignature(secret, body, r.Header.Get("X-Signature-256")) {
			http.Error(w, "bad signature", http.StatusUnauthorized)
			return
		}

		var event webhook.WebhookPayload
		if err := json.Unmarshal(body, &event); err != nil {
			http.Error(w, "invalid JSON", http.StatusBadRequest)
			return
		}

		name, version := "", ""
		if event.Server != nil {
			name, version = event.Server.Name, event.Server.Version
		}
		fmt.Fprintf(out, "%s %s %s %s\n", event.Timestamp.Format("2006-01-02T15:04:05Z07:00"), event.EventType, name, version)
		w.WriteHeader(http.StatusNoContent)
	})
}

// validSignature checks "sha256=<hex>" against the HMAC-SHA256 of body.
func validSignature(secret string, body []byte, header string) bool {
	got, ok := strings.CutPrefix(header, "sha256=")
	if !ok {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	want := hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(got), []byte(want))
}
