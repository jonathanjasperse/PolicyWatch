package mail

import "testing"

func TestMailto(t *testing.T) {
	got := MailtoURL(Message{To: []string{"rep@example.gov", " "}, Subject: "Vote no on H.R. 1 & more", Body: "Dear Rep,\nThanks!"})
	want := "mailto:rep@example.gov?subject=Vote%20no%20on%20H.R.%201%20%26%20more&body=Dear%20Rep%2C%0D%0AThanks%21"
	if got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
	if err := (Message{To: []string{"bad"}, Body: "x"}).Clean().Validate(); err == nil {
		t.Fatal("expected invalid address")
	}
}
