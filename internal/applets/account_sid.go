package applets

import (
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/sys/windows"
)

// accountSID is who a name or a number is: root and 0 are the Administrators, this session's account and
// its number itself -- as a group, its primary group -- and another name whoever Windows says.
func accountSID(name string, group bool) (*windows.SID, error) {
	if number, err := strconv.Atoi(name); err == nil {
		switch number {
		case 0:
			name = rootUserName
		case defaultWindowsUID:
			name = accountName()
		default:
			return nil, fmt.Errorf("unknown id %s", name)
		}
	}
	if name == rootUserName {
		return windows.CreateWellKnownSid(windows.WinBuiltinAdministratorsSid)
	}
	token := windows.GetCurrentProcessToken()
	if strings.EqualFold(name, accountName()) {
		if group {
			primary, err := token.GetTokenPrimaryGroup()
			if err != nil {
				return nil, err
			}
			return primary.PrimaryGroup.Copy()
		}
		user, err := token.GetTokenUser()
		if err != nil {
			return nil, err
		}
		return user.User.Sid.Copy()
	}
	sid, _, _, err := windows.LookupSID("", strings.ReplaceAll(name, "/", `\`))
	return sid, err
}

// sidName is what `ls -l` and `id` call an owner: a user's account, a group's name, or root.
func sidName(sid *windows.SID) string {
	if sid == nil {
		return "root"
	}
	if account, _, kind, err := sid.LookupAccount(""); err == nil && kind != windows.SidTypeUser && !sid.IsWellKnown(windows.WinBuiltinAdministratorsSid) {
		return account
	}
	return ownerAccountName(sid)
}

// openForOwner opens a file to read or set who owns it: the link itself, or what it names.
func openForOwner(native string, link bool, access uint32) (windows.Handle, error) {
	name, err := windows.UTF16PtrFromString(native)
	if err != nil {
		return 0, err
	}
	flags := uint32(windows.FILE_FLAG_BACKUP_SEMANTICS)
	if link {
		flags |= windows.FILE_FLAG_OPEN_REPARSE_POINT
	}
	return windows.CreateFile(name, access, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil,
		windows.OPEN_EXISTING, flags, 0)
}

func ownershipOf(native string, link bool) (*windows.SID, *windows.SID, error) {
	handle, err := openForOwner(native, link, windows.READ_CONTROL)
	if err != nil {
		return nil, nil, err
	}
	defer windows.CloseHandle(handle)
	descriptor, err := windows.GetSecurityInfo(handle, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.GROUP_SECURITY_INFORMATION)
	if err != nil {
		return nil, nil, err
	}
	owner, _, err := descriptor.Owner()
	if err != nil {
		return nil, nil, err
	}
	group, _, err := descriptor.Group()
	return owner, group, err
}

// withOwnerPrivileges runs change with the privileges an administrator's session holds and does not use
// unasked: to take a file and to give one away. A session without them runs it all the same.
func withOwnerPrivileges(change func()) {
	var token windows.Token
	if windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_ADJUST_PRIVILEGES|windows.TOKEN_QUERY, &token) == nil {
		defer token.Close()
		for _, name := range []string{"SeTakeOwnershipPrivilege", "SeRestorePrivilege", "SeBackupPrivilege"} {
			wide, err := windows.UTF16PtrFromString(name)
			if err != nil {
				continue
			}
			privileges := windows.Tokenprivileges{PrivilegeCount: 1}
			privileges.Privileges[0].Attributes = windows.SE_PRIVILEGE_ENABLED
			if windows.LookupPrivilegeValue(nil, wide, &privileges.Privileges[0].Luid) == nil {
				_ = windows.AdjustTokenPrivileges(token, false, &privileges, 0, nil, nil)
			}
		}
	}
	change()
}
