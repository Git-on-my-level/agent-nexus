//go:build windows

package storage

import (
	"os"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

func privateAccessBackupScratchName() (string, error) {
	sid, err := currentProcessUserSID()
	if err != nil {
		return "", err
	}
	// os.Geteuid is -1 for every Windows account. The SID is the per-user name.
	text := sid.String()
	if text == "" || strings.Contains(text, `\`) || strings.Contains(text, `/`) {
		return "", errBackupScratchNotPrivate
	}
	return "anx-backup-verification-" + text, nil
}

func securePrivateAccessBackupScratch(dir string) error {
	return secureWindowsPrivatePath(dir, true)
}

func securePrivateAccessBackupPayload(path string) error {
	return secureWindowsPrivatePath(path, false)
}

func currentProcessUserSID() (*windows.SID, error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, err
	}
	if user == nil || user.User.Sid == nil {
		return nil, errBackupScratchNotPrivate
	}
	return user.User.Sid.Copy()
}

func secureWindowsPrivatePath(path string, directory bool) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return errBackupScratchNotPrivate
	}
	if directory {
		if !info.IsDir() {
			return errBackupScratchNotPrivate
		}
	} else if !info.Mode().IsRegular() {
		return errBackupScratchNotPrivate
	}
	sid, err := currentProcessUserSID()
	if err != nil {
		return err
	}
	// Never tighten or use a directory another account created.
	if err := windowsPathOwnedBy(path, sid); err != nil {
		return err
	}
	inherit := uint32(windows.NO_INHERITANCE)
	if directory {
		inherit = windows.SUB_CONTAINERS_AND_OBJECTS_INHERIT
	}
	if err := grantUserOnlyDACL(path, sid, inherit); err != nil {
		return err
	}
	return userOnlyDACL(path, sid)
}

func windowsPathOwnedBy(path string, sid *windows.SID) error {
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	owner, _, err := sd.Owner()
	if err != nil {
		return err
	}
	if owner == nil || !owner.Equals(sid) {
		return errBackupScratchNotPrivate
	}
	return nil
}

func grantUserOnlyDACL(path string, sid *windows.SID, inherit uint32) error {
	acl, err := windows.ACLFromEntries([]windows.EXPLICIT_ACCESS{{
		AccessPermissions: windows.GENERIC_ALL,
		AccessMode:        windows.GRANT_ACCESS,
		Inheritance:       inherit,
		Trustee: windows.TRUSTEE{
			TrusteeForm:  windows.TRUSTEE_IS_SID,
			TrusteeType:  windows.TRUSTEE_IS_USER,
			TrusteeValue: windows.TrusteeValueFromSID(sid),
		},
	}}, nil)
	if err != nil {
		return err
	}
	return windows.SetNamedSecurityInfo(
		path,
		windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION,
		nil,
		nil,
		acl,
		nil,
	)
}

func userOnlyDACL(path string, sid *windows.SID) error {
	sd, err := windows.GetNamedSecurityInfo(
		path,
		windows.SE_FILE_OBJECT,
		windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION,
	)
	if err != nil {
		return err
	}
	owner, _, err := sd.Owner()
	if err != nil {
		return err
	}
	if owner == nil || !owner.Equals(sid) {
		return errBackupScratchNotPrivate
	}
	dacl, _, err := sd.DACL()
	if err != nil || dacl == nil || dacl.AceCount == 0 {
		return errBackupScratchNotPrivate
	}
	for i := uint32(0); i < uint32(dacl.AceCount); i++ {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(dacl, i, &ace); err != nil {
			return err
		}
		if ace == nil || ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE {
			return errBackupScratchNotPrivate
		}
		aceSID := (*windows.SID)(unsafe.Pointer(&ace.SidStart))
		if !aceSID.Equals(sid) {
			return errBackupScratchNotPrivate
		}
	}
	return nil
}
