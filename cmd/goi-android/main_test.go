package main

import (
	"encoding/xml"
	"testing"
)

func TestInternetPermission(t *testing.T) {
	for _, internet := range []bool{false, true} {
		app := manifestOptions{ID: "io.example.notes", Name: `Notes & "Lists"`, Internet: internet}
		data, err := app.render()
		if err != nil {
			t.Fatal(err)
		}
		var m struct {
			Permissions []struct {
				Name string `xml:"http://schemas.android.com/apk/res/android name,attr"`
			} `xml:"uses-permission"`
			Application struct {
				Label     string `xml:"label,attr"`
				Cleartext string `xml:"usesCleartextTraffic,attr"`
			} `xml:"application"`
		}
		if err := xml.Unmarshal(data, &m); err != nil {
			t.Fatal(err)
		}
		if m.Application.Label != app.Name || m.Application.Cleartext == "true" {
			t.Fatal(m.Application)
		}
		if internet {
			if len(m.Permissions) != 1 || m.Permissions[0].Name != "android.permission.INTERNET" {
				t.Fatal(m.Permissions)
			}
		} else if len(m.Permissions) != 0 {
			t.Fatal(m.Permissions)
		}
	}
}
