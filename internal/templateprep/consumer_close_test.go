package templateprep

import (
	"context"
	"testing"
)

func TestConsumerAdmissionClosesBeforeJoining(t *testing.T) {
	s, view := preparedFixture(t)
	port, session, request := openReadSession(t, s, view)
	s.CloseConsumerAdmission("reader")
	if _, err := port.ReadWorkspaceTemplateFiles(context.Background(), session.Session, request); err == nil {
		t.Fatal("closed consumer retained read authority")
	}
	s.mu.Lock()
	grants, sessions := len(s.grants), len(s.sessions)
	s.mu.Unlock()
	if grants != 0 || sessions != 0 {
		t.Fatalf("authority retained: grants=%d sessions=%d", grants, sessions)
	}
	if err := s.CloseConsumer(context.Background(), "reader"); err != nil {
		t.Fatal(err)
	}
}
