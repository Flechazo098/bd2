package release

import (
	"archive/zip"
	"bd2server/internal/common/util"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	maxManifestBytes  = 32 << 20
	maxChangelogBytes = 2 << 20
)

// DefaultClient bounds connection setup; downloads are bounded by context.
var DefaultClient = &http.Client{Transport: &http.Transport{
	Proxy:                 http.ProxyFromEnvironment,
	TLSHandshakeTimeout:   15 * time.Second,
	ResponseHeaderTimeout: 30 * time.Second,
	IdleConnTimeout:       60 * time.Second,
}}

func get(ctx context.Context, client *http.Client, address string) (*http.Response, error) {
	if client == nil {
		client = DefaultClient
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Cache-Control", "no-cache")
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	if response.StatusCode != http.StatusOK {
		err := fmt.Errorf("GET %s: %w", request.URL.Redacted(), util.ResponseError(response))
		_ = response.Body.Close()
		return nil, err
	}
	return response, nil
}

func readLimited(ctx context.Context, client *http.Client, address string, limit int64) ([]byte, error) {
	response, err := get(ctx, client, address)
	if err != nil {
		return nil, err
	}
	defer func() { _ = response.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(response.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(raw)) > limit {
		return nil, fmt.Errorf("GET %s: response exceeds %d bytes", address, limit)
	}
	return raw, nil
}

// FetchManifest downloads and verifies the signed manifest at address.
func FetchManifest(ctx context.Context, client *http.Client, address string, keys []TrustedKey) (Manifest, []byte, error) {
	if address == "" {
		return Manifest{}, nil, errors.New("release: no manifest URL is configured")
	}
	if _, err := Resolve(address, address); err != nil {
		return Manifest{}, nil, err
	}
	raw, err := readLimited(ctx, client, address, maxManifestBytes)
	if err != nil {
		return Manifest{}, nil, err
	}
	manifest, err := Verify(raw, keys)
	if err != nil {
		return Manifest{}, nil, err
	}
	if manifest.Channel != BuiltinChannel().Name {
		return Manifest{}, nil, errors.New("release: manifest belongs to a different release channel")
	}
	return manifest, raw, nil
}

// Progress receives the bytes written so far for one file.
type Progress func(name string, done, total int64)

// Download fetches file into directory unless a verified copy already exists,
// and returns its path. The file appears under its final name only after its
// size and SHA-256 matched, so a partial download is never mistaken for one.
func Download(ctx context.Context, client *http.Client, manifestURL string, file File, directory string, progress Progress) (string, error) {
	target := filepath.Join(directory, file.Name)
	if Matches(target, file) {
		return target, nil
	}
	address, err := Resolve(manifestURL, file.URL)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return "", err
	}
	if !digestPattern.MatchString(file.SHA256) || file.Size <= 0 {
		return "", errors.New("release: invalid file metadata")
	}
	if client == nil {
		client = DefaultClient
	}
	lock, err := util.TryLockFile(filepath.Join(directory, "."+file.Name+".lock"))
	if err != nil {
		return "", err
	}
	defer func() { _ = lock.Close() }()
	if Matches(target, file) {
		return target, nil
	}
	part := filepath.Join(directory, "."+file.Name+"-"+file.SHA256+".part")
	if info, err := os.Lstat(part); err == nil && !info.Mode().IsRegular() {
		return "", errors.New("release: partial download must be a regular file")
	}
	out, err := os.OpenFile(part, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return "", err
	}
	if err := receiveFile(ctx, client, address, file, out, progress); err != nil {
		_ = out.Close()
		return "", err
	}
	if err := out.Close(); err != nil {
		return "", err
	}
	if err := util.ReplaceFile(part, target); err != nil {
		return "", err
	}
	return target, nil
}

func receiveFile(ctx context.Context, client *http.Client, address string, file File, out *os.File, progress Progress) error {
	offset, err := out.Seek(0, io.SeekEnd)
	if err != nil {
		return err
	}
	if offset > file.Size {
		return discardPartial(out, file.Name)
	}
	for attempt := 0; offset < file.Size; attempt++ {
		if progress != nil {
			progress(file.Name, offset, file.Size)
		}
		previous := offset
		offset, err = receiveRange(ctx, client, address, file, out, offset, progress)
		if err == nil || offset == file.Size {
			break
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if attempt >= 2 || offset <= previous {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Duration(attempt+1) * time.Second):
		}
	}
	if _, err := out.Seek(0, io.SeekStart); err != nil {
		return err
	}
	digest := sha256.New()
	size, err := io.Copy(digest, out)
	if err != nil {
		return err
	}
	if size != file.Size || hex.EncodeToString(digest.Sum(nil)) != file.SHA256 {
		return discardPartial(out, file.Name)
	}
	return out.Sync()
}

func discardPartial(out *os.File, name string) error {
	return errors.Join(fmt.Errorf("release: %s failed verification; the download was discarded", name), out.Truncate(0))
}

func receiveRange(ctx context.Context, client *http.Client, address string, file File, out *os.File, offset int64, progress Progress) (int64, error) {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return offset, err
	}
	request.Header.Set("Accept-Encoding", "identity")
	if offset > 0 {
		request.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
	}
	timer := time.AfterFunc(45*time.Second, func() { cancel(context.DeadlineExceeded) })
	defer timer.Stop()
	response, err := client.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return offset, context.Cause(ctx)
		}
		return offset, err
	}
	defer func() { _ = response.Body.Close() }()
	switch response.StatusCode {
	case http.StatusPartialContent:
		want := fmt.Sprintf("bytes %d-%d/%d", offset, file.Size-1, file.Size)
		if response.Header.Get("Content-Range") != want {
			return offset, fmt.Errorf("release: unexpected range for %s: expected %s", file.Name, want)
		}
	case http.StatusOK:
		if offset > 0 {
			if err := out.Truncate(0); err != nil {
				return offset, err
			}
			if _, err := out.Seek(0, io.SeekStart); err != nil {
				return offset, err
			}
			offset = 0
		}
	default:
		return offset, fmt.Errorf("GET %s: %w", request.URL.Redacted(), util.ResponseError(response))
	}
	buffer := make([]byte, 256<<10)
	for {
		n, readErr := response.Body.Read(buffer)
		if n > 0 {
			timer.Reset(45 * time.Second)
			if int64(n) > file.Size-offset {
				return 0, discardPartial(out, file.Name)
			}
			if _, err := out.Write(buffer[:n]); err != nil {
				return offset, err
			}
			offset += int64(n)
			if progress != nil {
				progress(file.Name, offset, file.Size)
			}
		}
		if errors.Is(readErr, io.EOF) {
			if offset != file.Size {
				return offset, io.ErrUnexpectedEOF
			}
			return offset, nil
		}
		if readErr != nil {
			if ctx.Err() != nil {
				return offset, context.Cause(ctx)
			}
			return offset, readErr
		}
	}
}

// Matches reports whether path exists with file's size and digest.
func Matches(path string, file File) bool {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() != file.Size {
		return false
	}
	sum, err := util.SHA256File(path)
	return err == nil && sum == file.SHA256
}

// Extract unpacks a verified zip archive into an empty directory, refusing
// entries that would escape it.
func Extract(archive, directory string) error {
	reader, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer func() { _ = reader.Close() }()
	root, err := filepath.Abs(directory)
	if err != nil {
		return err
	}
	for _, entry := range reader.File {
		name := filepath.FromSlash(entry.Name)
		target := filepath.Join(root, name)
		if !strings.HasPrefix(target, root+string(filepath.Separator)) || filepath.IsAbs(name) {
			return fmt.Errorf("release: archive entry %q escapes the target", entry.Name)
		}
		if entry.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if !entry.Mode().IsRegular() {
			return fmt.Errorf("release: archive entry %q is not a regular file", entry.Name)
		}
		if err := extractFile(entry, target); err != nil {
			return err
		}
	}
	return nil
}

func extractFile(entry *zip.File, target string) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	source, err := entry.Open()
	if err != nil {
		return err
	}
	defer func() { _ = source.Close() }()
	mode := os.FileMode(0o644)
	if entry.Mode()&0o111 != 0 {
		mode = 0o755
	}
	out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	if _, err = io.Copy(out, io.LimitReader(source, int64(entry.UncompressedSize64)+1)); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

// FetchSigned returns a changelog and its detached signature from the first
// mirror that serves both.
func FetchSigned(ctx context.Context, client *http.Client, addresses []string, keys []TrustedKey) ([]byte, []byte, string, error) {
	var failures []error
	for _, address := range addresses {
		if _, err := Resolve(address, address); err != nil {
			failures = append(failures, err)
			continue
		}
		raw, err := readLimited(ctx, client, address, maxChangelogBytes)
		if err == nil {
			var signature []byte
			if signature, err = readLimited(ctx, client, address+".sig", 4<<10); err == nil {
				if err = VerifyChangelog(raw, signature, keys); err == nil {
					return raw, signature, address, nil
				}
			}
		}
		failures = append(failures, err)
	}
	if len(failures) == 0 {
		return nil, nil, "", errors.New("release: no changelog source configured")
	}
	return nil, nil, "", errors.Join(failures...)
}
