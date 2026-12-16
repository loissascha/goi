package desktop

import "golang.org/x/sys/windows/registry"

// PrefersDark reads the application preference, separate from the shell theme.
func PrefersDark() bool {
	key, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE)
	if err != nil {
		return true
	}
	defer key.Close()
	light, _, err := key.GetIntegerValue("AppsUseLightTheme")
	return err != nil || light != 1
}
