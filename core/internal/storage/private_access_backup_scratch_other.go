//go:build !unix && !windows

package storage

func privateAccessBackupScratchName() (string, error) {
	return "", errBackupScratchNotPrivate
}

func securePrivateAccessBackupScratch(string) error {
	return errBackupScratchNotPrivate
}

func securePrivateAccessBackupPayload(string) error {
	return errBackupScratchNotPrivate
}
