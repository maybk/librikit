package app

import (
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func TestApplicationMenuForPlatform(t *testing.T) {
	for _, platform := range []string{"windows", "linux"} {
		if menu := applicationMenuForPlatform(platform); menu != nil {
			menu.Destroy()
			t.Fatalf("%s must not mount a native application menu", platform)
		}
	}

	menu := applicationMenuForPlatform("darwin")
	if menu == nil {
		t.Fatal("darwin must mount an application menu")
	}
	defer menu.Destroy()

	wantTop := []struct {
		label string
		role  application.Role
	}{
		{ApplicationName, application.AppMenu},
		{"File", application.FileMenu},
		{"Edit", application.EditMenu},
		{"View", application.ViewMenu},
		{"Window", application.WindowMenu},
	}
	for i, want := range wantTop {
		item := menu.ItemAt(i)
		if item == nil || item.Label() != want.label {
			got := "<nil>"
			if item != nil {
				got = item.Label()
			}
			t.Fatalf("top menu[%d] = %q, want %q", i, got, want.label)
		}
		if menu.FindByRole(want.role) != item {
			t.Fatalf("top menu[%d] (%q) missing expected role %v", i, want.label, want.role)
		}
	}
	if extra := menu.ItemAt(len(wantTop)); extra != nil {
		t.Fatalf("unexpected extra top menu item: %q", extra.Label())
	}

	requiredRoles := []application.Role{
		application.About,
		application.ServicesMenu,
		application.Hide,
		application.HideOthers,
		application.ShowAll,
		application.Quit,
		application.CloseWindow,
		application.Undo,
		application.Redo,
		application.Cut,
		application.Copy,
		application.Paste,
		application.SelectAll,
		application.ToggleFullscreen,
		application.Minimise,
		application.Zoom,
		application.BringAllToFront,
	}
	for _, role := range requiredRoles {
		if item := menu.FindByRole(role); item == nil {
			t.Fatalf("darwin menu missing required role %v", role)
		}
	}

	for _, forbiddenLabel := range []string{
		"Help",
		"Learn More",
		"Reload",
		"Force Reload",
		"Actual Size",
		"Zoom In",
		"Zoom Out",
	} {
		if item := menu.FindByLabel(forbiddenLabel); item != nil {
			t.Fatalf("menu must not contain %q", forbiddenLabel)
		}
	}
	for _, forbiddenRole := range []application.Role{
		application.HelpMenu,
		application.Reload,
		application.ForceReload,
		application.ResetZoom,
		application.ZoomIn,
		application.ZoomOut,
	} {
		if item := menu.FindByRole(forbiddenRole); item != nil {
			t.Fatalf("menu must not contain role %v (%q)", forbiddenRole, item.Label())
		}
	}

	viewSub := menu.FindByRole(application.ViewMenu).GetSubmenu()
	if viewSub == nil || viewSub.ItemAt(0) == nil {
		t.Fatal("View submenu must not be empty")
	}
	if viewSub.ItemAt(0).IsSeparator() {
		t.Fatal("View submenu must not start with a dangling separator")
	}
}
