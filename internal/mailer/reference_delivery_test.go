package mailer

import (
	"bytes"
	"fmt"
	"net"
	"net/textproto"
	"strings"
	"testing"
	"time"
)

// Simulate suppression after the caller has prepared the message but before
// the relay asks for its contents. No network connections leave loopback.
func TestReferenceWithdrawalAtRelay(t *testing.T) {
	d, db := designFixture(t)
	for _, h := range []int{0, 24, 1} {
		t.Run(fmt.Sprint(h), func(t *testing.T) {
			if _, err := db.Exec(exampleGrant); err != nil {
				t.Fatal(err)
			}
			msg := appointmentMessage(t, d, h)
			ln, err := net.Listen("tcp4", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer ln.Close()
			done := make(chan error, 1)
			go func() {
				done <- func() error {
					c, err := ln.Accept()
					if err != nil {
						return err
					}
					defer c.Close()
					if err = c.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
						return err
					}
					r := textproto.NewConn(c)
					if err = r.PrintfLine("220 localhost ESMTP"); err != nil {
						return err
					}
					for {
						line, err := r.ReadLine()
						if err != nil {
							return err
						}
						switch strings.Fields(line)[0] {
						case "EHLO", "HELO", "MAIL", "RCPT":
							err = r.PrintfLine("250 OK")
						case "DATA":
							if _, err = db.Exec("UPDATE reference_grants SET decision='withdrawn'"); err != nil {
								return err
							}
							if err = r.PrintfLine("354 continue"); err != nil {
								return err
							}
							data, err := r.ReadDotBytes()
							if err != nil {
								return err
							}
							if !bytes.Contains(data, []byte("brand@appointment.invalid")) || bytes.Contains(data, []byte("mark0@")) || bytes.Contains(data, []byte("List-Unsubscribe")) {
								return fmt.Errorf("expected a neutral branded appointment")
							}
							if err = r.PrintfLine("250 OK"); err != nil {
								return err
							}
						case "QUIT":
							return r.PrintfLine("221 bye")
						default:
							return fmt.Errorf("unexpected command")
						}
						if err != nil {
							return err
						}
					}
				}()
			}()
			host, port, _ := net.SplitHostPort(ln.Addr().String())
			client := NewSMTP(host, port, "", "", "", "", false, false, "office@example.invalid", "Example")
			if err = client.Send(t.Context(), msg); err != nil {
				ln.Close()
				t.Error(err)
			}
			if err = <-done; err != nil {
				t.Error(err)
			}
		})
	}
}
