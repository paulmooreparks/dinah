package desktopprofile

import (
	"golang.org/x/sys/windows"
	"strings"
	"testing"
)

func TestReceiptHasProtectedUserDACL(t *testing.T) {
	s, _ := startFixture(t)
	sd, err := windows.GetNamedSecurityInfo(s.ReceiptPath(), windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	control, _, err := sd.Control()
	if err != nil {
		t.Fatal(err)
	}
	if control&windows.SE_DACL_PROTECTED == 0 {
		t.Fatal("receipt inherits directory access")
	}
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	acl := sd.String()
	if strings.Count(acl, "(A;") != 1 || !strings.Contains(acl, user.User.Sid.String()) {
		t.Fatal("receipt does not have one explicit current-user access entry")
	}
}
