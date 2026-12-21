package main

import (
	"strings"
	"testing"

	sandflyplugin "github.com/ruslan-rv-ua/FlyClip/sandfly-plugin"
)

func TestSmoke(t *testing.T) {
	if strings.TrimSpace(version) == "" {
		t.Fatal("version must not be empty")
	}
	if strings.TrimSpace(sandflyplugin.Template) == "" {
		t.Fatal("embedded sandfly plugin template must not be empty")
	}
}
