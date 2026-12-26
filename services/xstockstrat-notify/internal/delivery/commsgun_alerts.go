package delivery

import (
	"fmt"
	"strings"

	notifyv1 "github.com/xstockstrat/contracts/gen/go/notify/v1"
	"github.com/xstockstrat/notify/internal/email"
	"github.com/xstockstrat/notify/internal/repository"
)

// These texts hold ids, counts, classes and config key names only: never a recipient, subject, body,
// URL, app id or key.

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

func undeliveredAlert(alertID, outboxID string, attempts int, errorClass, fallback string) *notifyv1.EmitAlertRequest {
	return internalAlert(CategoryCommsgun,
		"Email undelivered via commsgun: alert "+alertID,
		fmt.Sprintf("The email for alert %s was given up after %s (last error: %s). Fallback: %s. Outbox row %s.",
			alertID, plural(attempts, "attempt", "attempts"), errorClass, fallback, outboxID))
}

func drainAlert(reason string, rows []repository.SweptEmail, pending int) *notifyv1.EmitAlertRequest {
	var viaSendGrid, unconfirmed, dropped int
	for _, row := range rows {
		if row.Fallback != fallbackSendGrid {
			dropped++
			continue
		}
		viaSendGrid++
		if !row.FallbackSent {
			unconfirmed++
		}
	}
	tail := plural(pending, "email is", "emails are") + " still pending in the outbox."
	if reason == rerouteLostConfig {
		return internalAlert(CategoryCommsgun,
			"Commsgun is no longer ready: queued emails were rerouted",
			fmt.Sprintf("%s rerouted because commsgun is not ready in auto mode: %d handed to SendGrid (%d not confirmed), "+
				"%d dropped because SendGrid is not enabled. %s",
				plural(len(rows), "queued email was", "queued emails were"), viaSendGrid, unconfirmed, dropped, tail))
	}
	return internalAlert(CategoryCommsgun,
		"Queued emails were not sent after the switch to sendgrid",
		fmt.Sprintf("After the email provider was set to sendgrid, %s dropped because SendGrid is not enabled, and %s not confirmed. %s",
			plural(dropped, "pending email was", "pending emails were"),
			plural(unconfirmed, "SendGrid send was", "SendGrid sends were"), tail))
}

// pinnedAlert names the keys an operator has to set in config-ui.
func pinnedAlert(s email.Settings) *notifyv1.EmitAlertRequest {
	var missing []string
	note := ""
	if s.URL == "" {
		missing = append(missing, "commsgun.enqueue_url")
		note = " (an enqueue URL that is not a plain https URL counts as empty)"
	}
	if s.AppID == "" {
		missing = append(missing, "commsgun.app_id")
	}
	if s.To == "" {
		missing = append(missing, "commsgun.to_email")
	}
	verb := "are"
	if len(missing) == 1 {
		verb = "is"
	}
	return internalAlert(CategoryCommsgun,
		"Alert email is pinned to commsgun, which is not configured",
		fmt.Sprintf("notify.fanout.email_provider is commsgun, but %s %s empty%s. "+
			"No alert email is being sent or queued. Set the missing keys, or change the provider.",
			strings.Join(missing, ", "), verb, note))
}

func stalledKeyAlert(cause string, mode email.Mode) *notifyv1.EmitAlertRequest {
	why := fmt.Sprintf("notify.commsgun.app_key could not be read from the config service (cause: %s)", cause)
	if cause == string(email.KeyAbsent) {
		why = "notify.commsgun.app_key is not set (cause: absent)"
	}
	effect := "Alert email is pinned to commsgun: it stays queued, retrying, until the key is available."
	if mode == email.ModeAuto {
		effect = "In auto mode alert email goes through SendGrid until the key is available."
	}
	return internalAlert(CategoryCommsgun, "Commsgun is set up but its app key is not available", why+". "+effect)
}
