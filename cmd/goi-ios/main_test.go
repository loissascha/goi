package main

import (
	"encoding/xml"
	"slices"
	"testing"
)

func TestBundleInfo(t *testing.T) {
	const id, name = "io.goi.test", "Ü & <BUNDLE_ID>"
	info, err := bundleInfo(id, name)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Strings []string `xml:"dict>string"`
	}
	if err := xml.Unmarshal([]byte(info), &doc); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(doc.Strings, name) || !slices.Contains(doc.Strings, id) {
		t.Fatal(doc.Strings)
	}
	if _, err := bundleInfo(id, " "); err == nil {
		t.Fatal("accepted empty display name")
	}
	if _, err := bundleInfo("<invalid>", name); err == nil {
		t.Fatal("accepted invalid bundle identifier")
	}
}
