package main

import (
	"errors"
	"net"
	"testing"
)

func TestFetchIMAPAttachmentsStartTLSDialError(t *testing.T) {
	var cfg config
	cfg.Input.IMAP.Security = "starttls"
	cfg.Input.IMAP.Server = "127.0.0.1" // Missing port, so Dial fails without a network connection.

	err := fetchIMAPAttachments(&cfg)
	var addrErr *net.AddrError
	if !errors.As(err, &addrErr) {
		t.Fatalf("expected a dial address error, got %v", err)
	}
}
