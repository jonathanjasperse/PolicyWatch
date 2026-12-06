// Package modelmgr finds, downloads and verifies the local language model.
package modelmgr

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
)

// The bundled model: Qwen3.5 2B, Q4_K_M quantization (Apache-2.0).
const (
	DefaultFile   = "Qwen3.5-2B-Q4_K_M.gguf"
	DefaultURL    = "https://huggingface.co/unsloth/Qwen3.5-2B-GGUF/resolve/main/Qwen3.5-2B-Q4_K_M.gguf"
	DefaultSHA256 = "aaf42c8b7c3cab2bf3d69c355048d4a0ee9973d48f16c731c0520ee914699223"
	DefaultSize   = 1280835840
	DefaultName   = "Qwen3.5 2B"
)

// SearchDirs lists where models are looked for, in order: next to the
// executable (the Windows installer puts it there), inside a macOS app
// bundle's Resources, the user's data directory and the working directory.
func SearchDirs(dataDir string) []string {
	var dirs []string
	if exe, err := os.Executable(); err == nil {
		if r, err := filepath.EvalSymlinks(exe); err == nil {
			exe = r
		}
		d := filepath.Dir(exe)
		dirs = append(dirs, filepath.Join(d, "models"))
		if runtime.GOOS == "darwin" {
			dirs = append(dirs, filepath.Join(d, "..", "Resources", "models"))
		}
	}
	dirs = append(dirs, filepath.Join(dataDir, "models"))
	if wd, err := os.Getwd(); err == nil {
		dirs = append(dirs, filepath.Join(wd, "models"))
	}
	return dirs
}

// Candidate is a model file found on disk.
type Candidate struct {
	Path string `json:"path"`
	Name string `json:"name"`
	Size int64  `json:"size"`
}

// Find returns usable model files, the preferred one first.
func Find(dataDir, configured string) []Candidate {
	var out []Candidate
	seen := map[string]bool{}
	add := func(p string) {
		abs, err := filepath.Abs(p)
		if err != nil || seen[strings.ToLower(abs)] {
			return
		}
		fi, err := os.Stat(abs)
		if err != nil || fi.IsDir() || fi.Size() < 64<<20 {
			return
		}
		base := filepath.Base(abs)
		if !strings.EqualFold(filepath.Ext(base), ".gguf") || strings.HasPrefix(strings.ToLower(base), "mmproj") {
			return
		}
		seen[strings.ToLower(abs)] = true
		out = append(out, Candidate{Path: abs, Name: DisplayName(base), Size: fi.Size()})
	}
	if configured != "" {
		add(configured)
	}
	for _, d := range SearchDirs(dataDir) {
		m, _ := filepath.Glob(filepath.Join(d, "*.gguf"))
		sort.Slice(m, func(i, j int) bool {
			return strings.EqualFold(filepath.Base(m[i]), DefaultFile) && !strings.EqualFold(filepath.Base(m[j]), DefaultFile)
		})
		for _, p := range m {
			add(p)
		}
	}
	return out
}

// DisplayName turns a file name into a readable model name.
func DisplayName(file string) string {
	if strings.EqualFold(file, DefaultFile) {
		return DefaultName
	}
	n := strings.TrimSuffix(file, filepath.Ext(file))
	return strings.ReplaceAll(n, "-", " ")
}

// Progress reports a download.
type Progress struct {
	Done  int64   `json:"done"`
	Total int64   `json:"total"`
	Rate  float64 `json:"rate"`  // bytes per second
	Phase string  `json:"phase"` // downloading | verifying
}

// Download fetches the default model into dir, resuming a partial download
// and checking its SHA-256 before it is used.
func Download(ctx context.Context, dir string, progress func(Progress)) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	dest := filepath.Join(dir, DefaultFile)
	part := dest + ".part"
	var have int64
	if fi, err := os.Stat(part); err == nil {
		have = fi.Size()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, DefaultURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "PolicyWatch/1.0")
	if have > 0 && have < DefaultSize {
		req.Header.Set("Range", "bytes="+strconv.FormatInt(have, 10)+"-")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	flags := os.O_CREATE | os.O_WRONLY
	switch resp.StatusCode {
	case http.StatusPartialContent:
		flags |= os.O_APPEND
	case http.StatusOK:
		have = 0
		flags |= os.O_TRUNC
	default:
		return "", fmt.Errorf("download failed: HTTP %d", resp.StatusCode)
	}
	f, err := os.OpenFile(part, flags, 0o644)
	if err != nil {
		return "", err
	}
	buf := make([]byte, 1<<20)
	done := have
	start, last := time.Now(), time.Time{}
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, err := f.Write(buf[:n]); err != nil {
				f.Close()
				return "", err
			}
			done += int64(n)
			if progress != nil && time.Since(last) > 250*time.Millisecond {
				last = time.Now()
				rate := float64(done-have) / time.Since(start).Seconds()
				progress(Progress{Done: done, Total: DefaultSize, Rate: rate, Phase: "downloading"})
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			f.Close()
			return "", rerr
		}
	}
	if err := f.Close(); err != nil {
		return "", err
	}
	if progress != nil {
		progress(Progress{Done: done, Total: DefaultSize, Phase: "verifying"})
	}
	if err := Verify(part); err != nil {
		_ = os.Remove(part)
		return "", err
	}
	if err := os.Rename(part, dest); err != nil {
		return "", err
	}
	return dest, nil
}

// Verify checks the default model's size and SHA-256.
func Verify(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return err
	}
	if fi.Size() != DefaultSize {
		return fmt.Errorf("model file is %d bytes, expected %d", fi.Size(), DefaultSize)
	}
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	if hex.EncodeToString(h.Sum(nil)) != DefaultSHA256 {
		return errors.New("model checksum does not match; the download was corrupted")
	}
	return nil
}
