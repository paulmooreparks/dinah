// Package relaywire defines admission before an opaque MCP byte stream.
// It deliberately imports no MCP server or desktop code.
package relaywire

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"
)

// Version is the admission protocol the relay and the window speak. Both are
// built from one source tree, and a window refuses a relay of another version,
// and a relay a window of another, by name and without falling back to anything
// else. A change to the admission line or to what follows it raises Version.
const Version = 1

const prefix = "dinah-relay/"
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

// Offer reads the admission line and returns the protocol version the relay
// offered and its route capability. It checks only the line's form: the host
// must compare the version with Version and look the capability up in its live
// route table.
func Offer(r io.Reader) (version int, token string, err error) {
	line, err := ReadLine(r)
	if err != nil {
		return 0, "", err
	}
	rest, ok := strings.CutPrefix(line, prefix)
	if !ok {
		return 0, "", errors.New("relay admission refused")
	}
	number, token, ok := strings.Cut(rest, " ")
	version, convErr := strconv.Atoi(number)
	if !ok || convErr != nil || version < 1 || !validToken(token) {
		return 0, "", errors.New("relay admission refused")
	}
	return version, token, nil
}

// Token reads an admission line that offers this package's Version.
func Token(r io.Reader) (string, error) {
	version, token, err := Offer(r)
	if err != nil {
		return "", err
	}
	if version != Version {
		return "", &VersionError{Host: Version, Relay: version}
	}
	return token, nil
}

// VersionError reports a relay and a window that speak different admission
// protocols. Nothing is served and nothing falls back to another helper.
type VersionError struct{ Host, Relay int }

func (e *VersionError) Error() string {
	return fmt.Sprintf("this relay program speaks protocol %d and the window speaks protocol %d; restart the window, or reinstall so both come from one build", e.Relay, e.Host)
}

// Refusal is the reply a host gives to a relay that offered another version.
func Refusal(offered int) string {
	return fmt.Sprintf("NO version host=%d relay=%d", Version, offered)
}

// Admit completes admission before exposing the stream as MCP transport. A
// stream that supports deadlines is given AdmissionTimeout and then has the
// deadline cleared; one that does not (the relay program's pipe, which has none)
// leaves the bound to its caller.
func Admit(c io.ReadWriter, token string) error {
	if !validToken(token) {
		return errors.New("invalid relay capability")
	}
	deadlines, bounded := c.(interface{ SetDeadline(time.Time) error })
	if bounded {
		// A file stream has the method and says it has no deadlines.
		if err := deadlines.SetDeadline(time.Now().Add(AdmissionTimeout)); errors.Is(err, os.ErrNoDeadline) {
			bounded = false
		} else if err != nil {
			return err
		}
	}
	if _, err := io.WriteString(c, prefix+strconv.Itoa(Version)+" "+token+"\n"); err != nil {
		return err
	}
	line, err := ReadLine(c)
	if err != nil {
		return err
	}
	if line != "OK" {
		var host, relay int
		if _, scanErr := fmt.Sscanf(line, "NO version host=%d relay=%d", &host, &relay); scanErr == nil {
			return &VersionError{Host: host, Relay: relay}
		}
		return errors.New("relay admission refused; restart the chat")
	}
	if bounded {
		return deadlines.SetDeadline(time.Time{})
	}
	return nil
}
