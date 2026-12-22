//go:build !js

package goi

func prefersTouch() bool { return Backend == "goiandroid" || Backend == "goiios" }
