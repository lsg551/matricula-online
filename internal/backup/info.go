package backup

func (b *Backup) Info() (info, error) {
	if !b.IsInitialized() {
		return info{}, ErrNotInitialized
	}
	return b.info, nil
}

func (b *Backup) DatabasePath() (string, error) {
	if !b.IsInitialized() {
		return "", ErrNotInitialized
	}
	return b.dbPath, nil
}
