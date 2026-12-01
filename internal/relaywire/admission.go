// Package relaywire defines admission before an opaque MCP byte stream.
// It deliberately imports no MCP server or desktop code.
package relaywire

import (
	"errors"
	"io"
	"net"
	"strings"
	"time"
)

const prefix = "dinah-relay/1 "
const MaxAdmission = 160
const AdmissionTimeout = 5 * time.Second

// ReadLine consumes only the admission line, leaving any pipelined MCP bytes
// in the stream. A buffered reader here would need to be retained by its caller.
func ReadLine(r io.Reader) (string, error) {
	line := make([]byte, 0, 64)
	var b [1]byte
	for len(line) < MaxAdmission {
		if _, err := io.ReadFull(r, b[:]); err != nil {
			return "", err
		}
		if b[0] == '\n' {
			return string(line), nil
		}
		line = append(line, b[0])
	}
	return "", errors.New("relay admission is too long")
}

func validToken(token string) bool {
	if len(token) < 26 || len(token) > 128 {
		return false
	}
	for _, c := range token {
		if !(c >= 'A' && c <= 'Z' || c >= '2' && c <= '7') {
			return false
		}
	}
	return true
}

// Token reads and checks an offered protocol version and route capability.
// The host must still look up the returned capability in its live route table.
func Token(r io.Reader) (string, error) {
	line, err := ReadLine(r)
	if err != nil {
		return "", err
	}
	token, ok := strings.CutPrefix(line, prefix)
	if !ok || !validToken(token) {
		return "", errors.New("relay admission refused")
	}
	return token, nil
}

// Admit completes admission before exposing the connection as MCP transport.
func Admit(c net.Conn, token string) error {
	if !validToken(token) {
		return errors.New("invalid relay capability")
	}
	if err := c.SetDeadline(time.Now().Add(AdmissionTimeout)); err != nil {
		return err
	}
	if _, err := io.WriteString(c, prefix+token+"\n"); err != nil {
		return err
	}
	line, err := ReadLine(c)
	if err != nil {
		return err
	}
	if line != "OK" {
		return errors.New("relay admission refused; restart the chat")
	}
	return c.SetDeadline(time.Time{})
}
