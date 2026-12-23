//go:build !js

package goi

func (*Router) openBrowser() error { return nil }
