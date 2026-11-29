package app

import "github.com/wailsapp/wails/v3/pkg/application"

// applicationMenuForPlatform 按目标平台返回系统应用菜单栏配置：
// macOS 挂载精简标准菜单（应用、文件、编辑、视图、窗口），移除默认外部帮助链接与页面刷新/缩放项；
// Windows 与 Linux 不挂载原生菜单栏，返回 nil。
func applicationMenuForPlatform(platform string) *application.Menu {
	if platform != "darwin" {
		return nil
	}

	menu := application.NewMenu()

	appMenu := addSubmenuWithRole(menu, ApplicationName, application.AppMenu)
	appMenu.Add("About " + ApplicationName).SetRole(application.About)
	appMenu.AddSeparator()
	appMenu.AddRole(application.ServicesMenu)
	appMenu.AddSeparator()
	appMenu.Add("Hide " + ApplicationName).SetAccelerator("CmdOrCtrl+h").SetRole(application.Hide)
	appMenu.AddRole(application.HideOthers)
	appMenu.AddRole(application.ShowAll)
	appMenu.AddSeparator()
	appMenu.Add("Quit " + ApplicationName).SetAccelerator("CmdOrCtrl+q").SetRole(application.Quit)

	fileMenu := addSubmenuWithRole(menu, "File", application.FileMenu)
	fileMenu.AddRole(application.CloseWindow)

	menu.AddRole(application.EditMenu)

	viewMenu := addSubmenuWithRole(menu, "View", application.ViewMenu)
	viewMenu.AddRole(application.OpenDevTools)
	if viewMenu.ItemAt(0) != nil {
		viewMenu.AddSeparator()
	}
	viewMenu.AddRole(application.ToggleFullscreen)

	windowMenu := addSubmenuWithRole(menu, "Window", application.WindowMenu)
	windowMenu.AddRole(application.Minimise)
	windowMenu.AddRole(application.Zoom)
	windowMenu.AddSeparator()
	windowMenu.AddRole(application.BringAllToFront)

	return menu
}

func addSubmenuWithRole(parent *application.Menu, label string, role application.Role) *application.Menu {
	idx := 0
	for parent.ItemAt(idx) != nil {
		idx++
	}
	sub := parent.AddSubmenu(label)
	if item := parent.ItemAt(idx); item != nil {
		item.SetRole(role)
	}
	return sub
}
