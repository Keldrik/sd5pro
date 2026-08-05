package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolveSize(t *testing.T) {
	cases := map[string]string{
		"2K":        "2K",
		"2k-16:9":   "2816x1584",
		"portrait":  "1584x2816",
		"square":    "2048x2048",
		"2048x1024": "2048x1024",
		"1.5K":      "1.5K",
	}
	for in, want := range cases {
		got, err := resolveSize(in)
		if err != nil || got != want {
			t.Fatalf("%q => %q (%v), want %q", in, got, err, want)
		}
	}
	if _, err := resolveSize("nope"); err == nil {
		t.Fatal("expected error for unknown size")
	}
}

func TestResolveFormat(t *testing.T) {
	f, ext, err := resolveFormat("PNG")
	if err != nil || f != "png" || ext != ".png" {
		t.Fatalf("png: %q %q %v", f, ext, err)
	}
	f, ext, err = resolveFormat("jpg")
	if err != nil || f != "jpeg" || ext != ".jpg" {
		t.Fatalf("jpg: %q %q %v", f, ext, err)
	}
	if _, _, err := resolveFormat("gif"); err == nil {
		t.Fatal("expected error")
	}
}

func TestReadPrompt(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "p.txt")
	if err := os.WriteFile(p, []byte("  hello world  \n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := readPrompt(p, nil)
	if err != nil || got != "hello world" {
		t.Fatalf("file: %q %v", got, err)
	}
	got, err = readPrompt("", []string{"a", "b"})
	if err != nil || got != "a b" {
		t.Fatalf("args: %q %v", got, err)
	}
}

func TestLoadImages(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a.png")
	if err := os.WriteFile(p, []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	one, err := loadImages(p)
	if err != nil {
		t.Fatal(err)
	}
	s, ok := one.(string)
	if !ok || s[:22] != "data:image/png;base64," {
		t.Fatalf("single: %T %v", one, one)
	}
	two, err := loadImages(p + "," + p)
	if err != nil {
		t.Fatal(err)
	}
	arr, ok := two.([]string)
	if !ok || len(arr) != 2 {
		t.Fatalf("multi: %T %v", two, two)
	}
	b, _ := json.Marshal(request{Model: "m", Prompt: "p", Image: one, Size: "2K"})
	if !strings.Contains(string(b), `"image":"data:image/png;base64,`) {
		t.Fatalf("marshal single: %s", b)
	}
	b, _ = json.Marshal(request{Model: "m", Prompt: "p", Image: two, Size: "2K"})
	if !strings.Contains(string(b), `"image":["data:image/png;base64,`) {
		t.Fatalf("marshal multi: %s", b)
	}
}

func TestRetryable(t *testing.T) {
	if !retryable(429, nil) || !retryable(503, nil) || !retryable(0, os.ErrDeadlineExceeded) {
		t.Fatal("should retry")
	}
	if retryable(400, nil) || retryable(200, nil) {
		t.Fatal("should not retry")
	}
}

func TestLoadDotEnv(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, ".env")
	content := "# comment\nBYTEPLUS_API_KEY=ark-test\nexport OTHER=\"quoted\"\n"
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("OTHER", "keep") // already set wins
	os.Unsetenv("BYTEPLUS_API_KEY")
	if err := loadDotEnv(p); err != nil {
		t.Fatal(err)
	}
	if got := os.Getenv("BYTEPLUS_API_KEY"); got != "ark-test" {
		t.Fatalf("key: %q", got)
	}
	if got := os.Getenv("OTHER"); got != "keep" {
		t.Fatalf("other overwritten: %q", got)
	}
}

func TestWriteMeta(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "x.json")
	if err := writeMeta(path, meta{Prompt: "p", Model: "m", Size: "2K", Format: "jpeg", Path: "img/x.jpg"}); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"prompt": "p"`) {
		t.Fatalf("meta: %s", b)
	}
}
