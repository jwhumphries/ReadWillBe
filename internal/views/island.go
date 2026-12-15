package views

import (
	"context"
	"encoding/json"
	"fmt"
	"io"

	"github.com/a-h/templ"
)

// DashboardReadingsProps mirrors DashboardReadingsProps in
// frontend/src/components/DashboardReadings.tsx.
type DashboardReadingsProps struct {
	PlanGroups []ReactPlanGroup `json:"planGroups"`
}

// DashboardReadings is the island that lists today's readings.
func DashboardReadings(props DashboardReadingsProps) templ.Component {
	return island("DashboardReadings", props, islandLoading())
}

// NotificationBellProps mirrors NotificationBellProps in
// frontend/src/components/NotificationBell.tsx, whose poll interval default
// the views keep.
type NotificationBellProps struct {
	InitialCount int `json:"initialCount"`
}

// NotificationBell is the navbar island that polls for due readings.
func NotificationBell(props NotificationBellProps) templ.Component {
	return island("NotificationBell", props, notificationBellFallback())
}

// PasswordInputProps mirrors the props views pass to PasswordInput in
// frontend/src/components/PasswordInput.tsx.
type PasswordInputProps struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Required    bool   `json:"required"`
	Placeholder string `json:"placeholder"`
}

// PasswordInput is the password field with a show/hide toggle.
func PasswordInput(props PasswordInputProps) templ.Component {
	return island("PasswordInput", props, passwordInputFallback(props))
}

// PlanEditorProps mirrors PlanEditorProps in
// frontend/src/components/PlanEditor.tsx.
type PlanEditorProps struct {
	InitialTitle    string              `json:"initialTitle"`
	InitialReadings []PlanEditorReading `json:"initialReadings"`
	ButtonText      string              `json:"buttonText,omitempty"`
}

// PlanEditorReading is one row of PlanEditorProps.InitialReadings. Draft
// readings carry no DateType.
type PlanEditorReading struct {
	ID       string `json:"id"`
	Date     string `json:"date"`
	DateType string `json:"dateType,omitempty"`
	Content  string `json:"content"`
}

// PlanEditor is the island that edits a plan's title and readings.
func PlanEditor(props PlanEditorProps) templ.Component {
	return island("PlanEditor", props, islandLoading())
}

// island renders <react-island> with JSON props around a no-JS fallback,
// which React replaces once the island mounts.
func island(name string, props any, fallback templ.Component) templ.Component {
	if fallback == nil {
		return failed(fmt.Errorf("island %s: a no-JS fallback is required", name))
	}
	b, err := json.Marshal(props)
	if err != nil {
		return failed(fmt.Errorf("island %s props: %w", name, err))
	}
	return islandElement(name, string(b), fallback)
}

func failed(err error) templ.Component {
	return templ.ComponentFunc(func(context.Context, io.Writer) error { return err })
}
