package views

// userInitial is the first letter of name, for the sidebar avatar.
func userInitial(name string) string {
	for _, r := range name {
		return string(r)
	}
	return ""
}
