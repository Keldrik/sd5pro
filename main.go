package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const (
	defaultEndpoint = "https://ark.ap-southeast.bytepluses.com/api/v3/images/generations"
	defaultModel    = "dola-seedream-5-0-pro-260628"
)

// Docs size table + resolution levels. Keys are lowercase.
var sizePresets = map[string]string{
	"1k": "1K", "1.5k": "1.5K", "2k": "2K",

	"1k-1:1": "1024x1024", "1k-4:3": "1152x864", "1k-3:4": "864x1152",
	"1k-16:9": "1424x800", "1k-9:16": "800x1424", "1k-3:2": "1248x832",
	"1k-2:3": "832x1248", "1k-21:9": "1568x672",

	"1.5k-1:1": "1536x1536", "1.5k-4:3": "1792x1344", "1.5k-3:4": "1344x1792",
	"1.5k-16:9": "2048x1152", "1.5k-9:16": "1152x2048", "1.5k-3:2": "1872x1248",
	"1.5k-2:3": "1248x1872", "1.5k-21:9": "2352x1008",

	"2k-1:1": "2048x2048", "2k-4:3": "2368x1776", "2k-3:4": "1776x2368",
	"2k-16:9": "2816x1584", "2k-9:16": "1584x2816", "2k-3:2": "2496x1664",
	"2k-2:3": "1664x2496", "2k-21:9": "3136x1344",

	// aliases default to 2K
	"square": "2048x2048", "portrait": "1584x2816", "landscape": "2816x1584",
	"1:1": "2048x2048", "4:3": "2368x1776", "3:4": "1776x2368",
	"16:9": "2816x1584", "9:16": "1584x2816", "3:2": "2496x1664",
	"2:3": "1664x2496", "21:9": "3136x1344",
}

type request struct {
	Model          string `json:"model"`
	Prompt         string `json:"prompt"`
	Image          any    `json:"image,omitempty"` // string or []string
	ResponseFormat string `json:"response_format"`
	OutputFormat   string `json:"output_format,omitempty"`
	Size           string `json:"size"`
	Watermark      bool   `json:"watermark"`
}

type response struct {
	Data []struct {
		URL string `json:"url"`
	} `json:"data"`
	Error *struct {
		Message string `json:"message"`
		Code    string `json:"code"`
	} `json:"error"`
}

type meta struct {
	Prompt    string    `json:"prompt"`
	Model     string    `json:"model"`
	Size      string    `json:"size"`
	Format    string    `json:"format"`
	Image     string    `json:"image,omitempty"`
	Watermark bool      `json:"watermark"`
	Created   time.Time `json:"created"`
	Duration  string    `json:"duration"`
	Path      string    `json:"path"`
}

func main() {
	_ = loadDotEnv(".env") // ponytail: stdlib .env; env vars already set win
	key := flag.String("key", os.Getenv("BYTEPLUS_API_KEY"), "API key (.env, BYTEPLUS_API_KEY, or -key)")
	model := flag.String("model", defaultModel, "model id")
	size := flag.String("size", "2K", "size: 1K|1.5K|2K|WxH|preset (e.g. 2k-16:9, portrait, square)")
	format := flag.String("format", "jpeg", "output format: jpeg|png")
	image := flag.String("image", "", "edit ref: path, URL, or comma-separated multi (i2i / blend)")
	promptFile := flag.String("f", "", "read prompt from file (use - for stdin)")
	watermark := flag.Bool("watermark", false, "add watermark")
	out := flag.String("out", "", "filename under img/ (default: timestamp.<format>)")
	openAfter := flag.Bool("open", false, "open image when done (macOS open)")
	endpoint := flag.String("endpoint", defaultEndpoint, "API endpoint")
	listSizes := flag.Bool("list-sizes", false, "print size presets and exit")
	flag.Parse()

	if *listSizes {
		printSizes()
		return
	}

	prompt, err := readPrompt(*promptFile, flag.Args())
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if prompt == "" {
		usage()
		os.Exit(2)
	}
	if *key == "" {
		fmt.Fprintln(os.Stderr, "missing API key: put BYTEPLUS_API_KEY in .env, export it, or pass -key")
		os.Exit(2)
	}

	resolved, err := resolveSize(*size)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	outFmt, ext, err := resolveFormat(*format)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}

	req := request{
		Model:          *model,
		Prompt:         prompt,
		ResponseFormat: "url",
		OutputFormat:   outFmt,
		Size:           resolved,
		Watermark:      *watermark,
	}
	if *image != "" {
		imgs, err := loadImages(*image)
		if err != nil {
			fmt.Fprintln(os.Stderr, "image:", err)
			os.Exit(2)
		}
		req.Image = imgs
	}

	stopProgress := startProgress("generating")
	start := time.Now()
	url, err := generate(*endpoint, *key, req)
	elapsed := time.Since(start)
	stopProgress(err == nil, elapsed)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	name := *out
	if name == "" {
		name = time.Now().Format("20060102-150405") + ext
	}
	path := filepath.Join("img", name)
	if err := os.MkdirAll("img", 0o755); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := download(url, path); err != nil {
		fmt.Fprintln(os.Stderr, "download:", err)
		os.Exit(1)
	}
	if err := writeMeta(path+".json", meta{
		Prompt:    prompt,
		Model:     *model,
		Size:      resolved,
		Format:    outFmt,
		Image:     *image,
		Watermark: *watermark,
		Created:   start.UTC(),
		Duration:  elapsed.Round(time.Millisecond).String(),
		Path:      path,
	}); err != nil {
		fmt.Fprintln(os.Stderr, "meta:", err)
		os.Exit(1)
	}
	if *openAfter {
		// ponytail: macOS only; Linux would be xdg-open
		_ = exec.Command("open", path).Start()
	}
	fmt.Println(path)
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: sd5pro [flags] <prompt>")
	fmt.Fprintln(os.Stderr, "  text-to-image:  sd5pro -size 2k-16:9 \"a cat\"")
	fmt.Fprintln(os.Stderr, "  image edit:     sd5pro -image photo.jpg \"make it rainy\"")
	fmt.Fprintln(os.Stderr, "  multi-blend:    sd5pro -image a.jpg,b.jpg \"merge styles\"")
	fmt.Fprintln(os.Stderr, "  from file:      sd5pro -f prompt.txt")
	fmt.Fprintln(os.Stderr, "  from stdin:     cat prompt.txt | sd5pro -f -")
	fmt.Fprintln(os.Stderr, "                  cat prompt.txt | sd5pro -")
	flag.PrintDefaults()
}

func readPrompt(file string, args []string) (string, error) {
	if file != "" {
		return readPromptSource(file)
	}
	if len(args) == 1 && args[0] == "-" {
		return readPromptSource("-")
	}
	return strings.TrimSpace(strings.Join(args, " ")), nil
}

func readPromptSource(src string) (string, error) {
	var b []byte
	var err error
	if src == "-" {
		b, err = io.ReadAll(os.Stdin)
	} else {
		b, err = os.ReadFile(src)
	}
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(b)), nil
}

func resolveFormat(s string) (format, ext string, err error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "jpg", "jpeg":
		return "jpeg", ".jpg", nil
	case "png":
		return "png", ".png", nil
	default:
		return "", "", fmt.Errorf("unknown format %q (jpeg|png)", s)
	}
}

func resolveSize(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "2K", nil
	}
	if v, ok := sizePresets[strings.ToLower(s)]; ok {
		return v, nil
	}
	// pass through WxH or already-canonical 1K/1.5K/2K
	if strings.Contains(s, "x") || strings.Contains(s, "X") {
		return strings.ToLower(s), nil
	}
	switch strings.ToUpper(s) {
	case "1K", "1.5K", "2K":
		return strings.ToUpper(s), nil
	}
	return "", fmt.Errorf("unknown size %q (try -list-sizes)", s)
}

func loadImages(spec string) (any, error) {
	parts := strings.Split(spec, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		switch {
		case strings.HasPrefix(p, "http://"), strings.HasPrefix(p, "https://"), strings.HasPrefix(p, "data:"):
			out = append(out, p)
		default:
			b, err := os.ReadFile(p)
			if err != nil {
				return nil, err
			}
			mime := mimeFromExt(filepath.Ext(p))
			out = append(out, "data:"+mime+";base64,"+base64.StdEncoding.EncodeToString(b))
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no images in %q", spec)
	}
	if len(out) == 1 {
		return out[0], nil
	}
	return out, nil
}

func mimeFromExt(ext string) string {
	switch strings.ToLower(ext) {
	case ".png":
		return "image/png"
	case ".webp":
		return "image/webp"
	case ".gif":
		return "image/gif"
	case ".bmp":
		return "image/bmp"
	case ".tif", ".tiff":
		return "image/tiff"
	case ".heic":
		return "image/heic"
	case ".heif":
		return "image/heif"
	default:
		return "image/jpeg"
	}
}

func printSizes() {
	fmt.Println("resolution: 1K  1.5K  2K")
	fmt.Println("aliases:    square  portrait  landscape  1:1  16:9  9:16  4:3  3:4  3:2  2:3  21:9")
	fmt.Println("presets:    {1k|1.5k|2k}-{1:1|4:3|3:4|16:9|9:16|3:2|2:3|21:9}")
	fmt.Println("raw:        <width>x<height>  e.g. 2048x1024")
	fmt.Println()
	order := []string{
		"1k-1:1", "1k-4:3", "1k-3:4", "1k-16:9", "1k-9:16", "1k-3:2", "1k-2:3", "1k-21:9",
		"1.5k-1:1", "1.5k-4:3", "1.5k-3:4", "1.5k-16:9", "1.5k-9:16", "1.5k-3:2", "1.5k-2:3", "1.5k-21:9",
		"2k-1:1", "2k-4:3", "2k-3:4", "2k-16:9", "2k-9:16", "2k-3:2", "2k-2:3", "2k-21:9",
	}
	for _, k := range order {
		fmt.Printf("  %-10s %s\n", k, sizePresets[k])
	}
}

func startProgress(label string) func(ok bool, d time.Duration) {
	done := make(chan struct{})
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		fmt.Fprint(os.Stderr, label)
		t := time.NewTicker(time.Second)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-t.C:
				fmt.Fprint(os.Stderr, ".")
			}
		}
	}()
	return func(ok bool, d time.Duration) {
		close(done)
		<-finished
		if ok {
			fmt.Fprintf(os.Stderr, " done (%s)\n", d.Round(time.Millisecond))
		} else {
			fmt.Fprintf(os.Stderr, " failed (%s)\n", d.Round(time.Millisecond))
		}
	}
}

func generate(endpoint, key string, req request) (string, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return "", err
	}

	var last error
	for attempt := 0; attempt < 2; attempt++ {
		if attempt > 0 {
			fmt.Fprintln(os.Stderr, "retrying after transient error...")
			time.Sleep(2 * time.Second)
		}
		url, status, err := doGenerate(endpoint, key, body)
		if err == nil {
			return url, nil
		}
		last = err
		if !retryable(status, err) {
			return "", err
		}
	}
	return "", last
}

func retryable(status int, err error) bool {
	if status == 429 || status >= 500 {
		return true
	}
	// network errors have status 0
	return status == 0 && err != nil
}

func doGenerate(endpoint, key string, body []byte) (url string, status int, err error) {
	httpReq, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return "", 0, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+key)

	client := &http.Client{Timeout: 5 * time.Minute}
	resp, err := client.Do(httpReq)
	if err != nil {
		return "", 0, err
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", resp.StatusCode, err
	}

	var out response
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", resp.StatusCode, fmt.Errorf("bad response (http %d): %s", resp.StatusCode, truncate(string(raw), 500))
	}
	if out.Error != nil && out.Error.Message != "" {
		return "", resp.StatusCode, fmt.Errorf("api error (http %d): %s (%s)", resp.StatusCode, out.Error.Message, out.Error.Code)
	}
	if resp.StatusCode >= 300 {
		return "", resp.StatusCode, fmt.Errorf("http %d: %s", resp.StatusCode, truncate(string(raw), 500))
	}
	if len(out.Data) == 0 || out.Data[0].URL == "" {
		return "", resp.StatusCode, fmt.Errorf("no image url in response: %s", truncate(string(raw), 500))
	}
	// per-image error object without url
	return out.Data[0].URL, resp.StatusCode, nil
}

func download(url, path string) error {
	client := &http.Client{Timeout: 5 * time.Minute}
	resp, err := client.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 500))
		return fmt.Errorf("http %d: %s", resp.StatusCode, truncate(string(body), 300))
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(f, resp.Body)
	return err
}

func writeMeta(path string, m meta) error {
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o644)
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

// loadDotEnv sets KEY=VAL from path for keys not already in the environment.
// Missing file is fine. No multiline values — enough for API keys.
func loadDotEnv(path string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		if strings.HasPrefix(k, "export ") {
			k = strings.TrimSpace(strings.TrimPrefix(k, "export "))
		}
		v = strings.TrimSpace(v)
		if len(v) >= 2 {
			if q := v[0]; (q == '"' || q == '\'') && v[len(v)-1] == q {
				v = v[1 : len(v)-1]
			}
		}
		if k == "" {
			continue
		}
		if _, exists := os.LookupEnv(k); !exists {
			_ = os.Setenv(k, v)
		}
	}
	return nil
}
