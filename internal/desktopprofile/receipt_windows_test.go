package desktopprofile

import (
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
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
	t.Logf("receipt security descriptor: %s", sd.String())
	if !hasExplicitUserAccess(t, sd, user.User.Sid) {
		t.Fatal("receipt does not have one explicit full-access current-user entry")
	}
}

func hasExplicitUserAccess(t *testing.T, sd *windows.SECURITY_DESCRIPTOR, user *windows.SID) bool {
	t.Helper()
	dacl, _, err := sd.DACL()
	if err != nil {
		t.Fatal(err)
	}
	if dacl == nil || dacl.AceCount != 1 {
		return false
	}
	var ace *windows.ACCESS_ALLOWED_ACE
	if err := windows.GetAce(dacl, 0, &ace); err != nil {
		t.Fatal(err)
	}
	const fileDeleteChild = 0x40 // FILE_DELETE_CHILD from Windows file access rights.
	const fileAllAccess = windows.STANDARD_RIGHTS_REQUIRED | windows.SYNCHRONIZE |
		windows.FILE_READ_DATA | windows.FILE_WRITE_DATA | windows.FILE_APPEND_DATA |
		windows.FILE_READ_EA | windows.FILE_WRITE_EA | windows.FILE_EXECUTE |
		fileDeleteChild | windows.FILE_READ_ATTRIBUTES | windows.FILE_WRITE_ATTRIBUTES
	if ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE || ace.Header.AceFlags != 0 || ace.Mask != fileAllAccess {
		return false
	}
	return windows.EqualSid((*windows.SID)(unsafe.Pointer(&ace.SidStart)), user)
}

func TestReceiptDACLComparesSIDIdentity(t *testing.T) {
	user, err := windows.StringToSid("S-1-5-32-544")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		sddl string
		want bool
	}{
		{"alias", "D:P(A;;FA;;;BA)", true},
		{"numeric", "D:P(A;;FA;;;S-1-5-32-544)", true},
		{"other user", "D:P(A;;FA;;;SY)", false},
		{"extra entry", "D:P(A;;FA;;;BA)(A;;FA;;;SY)", false},
		{"inherited", "D:P(A;ID;FA;;;BA)", false},
		{"denied", "D:P(D;;FA;;;BA)", false},
		{"read only", "D:P(A;;FR;;;BA)", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sd, err := windows.SecurityDescriptorFromString(tc.sddl)
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("descriptor %s, expected SID %s", sd.String(), user.String())
			if got := hasExplicitUserAccess(t, sd, user); got != tc.want {
				t.Fatalf("access check = %v, want %v for %s", got, tc.want, sd.String())
			}
		})
	}
}
