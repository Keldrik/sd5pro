# sd5pro

Tiny CLI for BytePlus ModelArk image generation (Seedream 5.0 Pro).

## Setup

```bash
go build -o sd5pro .
cp .env.example .env
# edit .env:
#   BYTEPLUS_API_KEY=ark-...
```

Priority for the API key: `-key` flag → existing env var → `.env` file.

Images land in `img/`. Each run also writes a sidecar `img/<name>.json` with prompt/model/size/timing.

## Usage

```bash
sd5pro [flags] <prompt>
```

### Text-to-image

```bash
sd5pro "a red fox in snow"
sd5pro -size 2k-16:9 "cinematic landscape"
sd5pro -size portrait -format png "full-body fashion shot"
sd5pro -out fox.jpg "a red fox in snow"
sd5pro -open "a red fox in snow"          # opens when done (macOS)
```

### Prompt from file or stdin

```bash
sd5pro -f prompt.txt
sd5pro -f - < prompt.txt
cat prompt.txt | sd5pro -
cat prompt.txt | sd5pro -f -
```

### Image edit (i2i)

Pass a local path or URL with `-image`. Prompt describes the edit.

```bash
sd5pro -image photo.jpg "make it rainy, neon reflections"
sd5pro -image https://example.com/ref.png "turn into watercolor"
```

### Multi-image blend

Comma-separated refs (up to 10 on 5.0-pro):

```bash
sd5pro -image face.jpg,style.png "blend face with this art style"
```

### Size presets

```bash
sd5pro -list-sizes
```

| Kind | Examples |
| --- | --- |
| Resolution | `1K`, `1.5K`, `2K` (default) |
| Aspect (2K) | `square`, `portrait`, `landscape`, `1:1`, `16:9`, `9:16`, `4:3`, `3:4`, `3:2`, `2:3`, `21:9` |
| Named preset | `2k-16:9`, `1k-1:1`, `1.5k-9:16`, … |
| Raw pixels | `2048x1024` |

### Flags

| Flag | Default | Description |
| --- | --- | --- |
| `-key` | `$BYTEPLUS_API_KEY` / `.env` | API key (required) |
| `-image` | | Ref image(s): path, URL, or `a,b,c` |
| `-size` | `2K` | Size preset or `WxH` |
| `-format` | `jpeg` | Output format: `jpeg` \| `png` |
| `-f` | | Read prompt from file (`-` = stdin) |
| `-out` | `img/<timestamp>.<ext>` | Output filename under `img/` |
| `-open` | `false` | Open image when done (`open` on macOS) |
| `-watermark` | `false` | Add “AI generated” watermark |
| `-model` | `dola-seedream-5-0-pro-260628` | Model / endpoint id |
| `-endpoint` | Ark ap-southeast images URL | API URL |
| `-list-sizes` | | Print presets and exit |

### Behavior notes

- Progress dots + elapsed time go to **stderr**; the image path goes to **stdout** (pipe-friendly).
- On HTTP **429** / **5xx** (or network failure), the request is **retried once** after 2s.
- API/HTTP errors include status code and response body snippet.
- Sidecar JSON example: `img/20260805-104122.jpg.json`

### Examples cheat-sheet

```bash
# key from .env (or export BYTEPLUS_API_KEY=...)

# quick generate
sd5pro "minimal logo, fox head, flat vector"

# widescreen PNG, open when done
sd5pro -size landscape -format png -open "sunset over fjord, 35mm"

# long prompt from file
sd5pro -f prompts/fox.txt -size 2k-1:1 -out fox.png -format png

# edit existing shot
sd5pro -image img/20260805-104122.jpg -out edit.jpg "add heavy fog"

# blend two refs
sd5pro -image person.jpg,background.jpg -size 2k-3:4 "place person in background, match lighting"
```
