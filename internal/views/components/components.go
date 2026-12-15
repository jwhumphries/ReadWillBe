// Package components holds the hand-written DaisyUI wrappers. It imports
// only templ and the standard library.
package components

import "github.com/a-h/templ"

// Level is the severity of an alert.
type Level string

// Levels map to DaisyUI alert variants.
const (
	LevelInfo    Level = "info"
	LevelSuccess Level = "success"
	LevelWarning Level = "warning"
	LevelError   Level = "error"
)

// AlertProps configures Alert.
type AlertProps struct {
	Level   Level
	Message string
	Class   string
}

// ConfirmModalProps configures ConfirmModal. ConfirmAttrs go on the confirm
// button, typically hx-delete and hx-target.
type ConfirmModalProps struct {
	ID           string
	TriggerLabel string
	TriggerClass string
	TriggerIcon  templ.Component
	Title        string
	Message      string
	ConfirmLabel string
	ConfirmAttrs templ.Attributes
}
