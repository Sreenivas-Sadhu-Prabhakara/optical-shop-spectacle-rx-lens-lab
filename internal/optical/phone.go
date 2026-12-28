package optical

import (
	"fmt"
	"net/url"
	"strings"
	"unicode"
)

// Countries the tool knows how to turn a local mobile number into an
// international one for.
const (
	India       = "IN"
	Philippines = "PH"
)

// NormalisePhone turns a mobile number as typed into international digits
// without a plus: "98765 43210" in India is "919876543210", "0917 123 4567" in
// the Philippines is "639171234567". A number it cannot place is refused, not
// guessed: a wrong country code sends the "ready" message to a stranger.
func NormalisePhone(raw, country string) (string, error) {
	s := strings.TrimSpace(raw)
	plus := strings.HasPrefix(s, "+")
	var d strings.Builder
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9':
			d.WriteRune(r)
		case r == '+' || r == '-' || r == '(' || r == ')' || r == '.' || unicode.IsSpace(r):
		default:
			return "", fmt.Errorf("%q has characters that are not part of a phone number", s)
		}
	}
	n := d.String()
	if n == "" {
		return "", fmt.Errorf("a mobile number is needed to tell the customer their glasses are ready")
	}
	if plus || strings.HasPrefix(n, "00") {
		n = strings.TrimPrefix(n, "00")
		switch {
		case strings.HasPrefix(n, "91") && len(n) == 12 && strings.ContainsRune("6789", rune(n[2])):
			return n, nil
		case strings.HasPrefix(n, "63") && len(n) == 12 && n[2] == '9':
			return n, nil
		case len(n) >= 8 && len(n) <= 15:
			return n, nil // another country, written in full by the person: kept as written
		}
		return "", fmt.Errorf("%q is not a complete international number", s)
	}
	switch country {
	case India:
		n = strings.TrimPrefix(n, "0")
		if len(n) == 12 && strings.HasPrefix(n, "91") {
			n = n[2:]
		}
		if len(n) == 10 && strings.ContainsRune("6789", rune(n[0])) {
			return "91" + n, nil
		}
		return "", fmt.Errorf("%q is not an Indian mobile number (10 digits starting 6, 7, 8 or 9): for a landline or another country write it with + and the country code", s)
	case Philippines:
		if len(n) == 12 && strings.HasPrefix(n, "63") {
			n = n[2:]
		}
		n = strings.TrimPrefix(n, "0")
		if len(n) == 10 && n[0] == '9' {
			return "63" + n, nil
		}
		return "", fmt.Errorf("%q is not a Philippine mobile number (09XX XXX XXXX): for another country write it with + and the country code", s)
	}
	return "", fmt.Errorf("set the shop's country in Settings before adding customers")
}

// PhoneDisplay writes international digits with a plus.
func PhoneDisplay(n string) string {
	if n == "" {
		return ""
	}
	return "+" + n
}

// ReadyMessage is the text the shop sends when a job is ready. It names the
// job and the shop and nothing about the prescription: an SMS can be read by
// anyone who picks up the phone.
func ReadyMessage(customerName, jobID, shopName, shopPhone string) (string, error) {
	if strings.TrimSpace(shopName) == "" {
		return "", fmt.Errorf("set the shop name in Settings first: a message from an unnamed shop looks like spam")
	}
	first := strings.Fields(customerName)
	who := "Hello"
	if len(first) > 0 {
		who = "Hello " + first[0]
	}
	msg := fmt.Sprintf("%s, your spectacles (job %s) are ready for collection at %s.", who, jobID, strings.TrimSpace(shopName))
	if p := strings.TrimSpace(shopPhone); p != "" {
		msg += " Call " + p + " with any questions."
	}
	return msg + " Please bring this message or your job number.", nil
}

// SMSLink is an sms: link (RFC 5724) that opens the phone's own messaging app
// with the text filled in. Nothing is sent until the person presses send.
func SMSLink(phone, text string) string {
	return "sms:+" + phone + "?body=" + escape(text)
}

// WhatsAppLink is a wa.me click-to-chat link. As with SMS, the person sends it.
func WhatsAppLink(phone, text string) string {
	return "https://wa.me/" + phone + "?text=" + escape(text)
}

// escape percent-encodes for a query value with spaces as %20: some phones
// show a "+" from form encoding literally in the message.
func escape(text string) string { return strings.ReplaceAll(url.QueryEscape(text), "+", "%20") }
