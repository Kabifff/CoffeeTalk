// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

// Package download fetches large files with resume, progress and safe unpacking.
package download

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// UserAgent is sent with every request.
var UserAgent = "CoffeeTalk (+https://github.com/Kabifff/CoffeeTalk)"

// Client is used for all downloads; no overall timeout because model files are large.
var Client = &http.Client{Transport: &http.Transport{
	Proxy:                 http.ProxyFromEnvironment,
	ResponseHeaderTimeout: 60 * time.Second,
	IdleConnTimeout:       90 * time.Second,
}}

// Reason is why a request failed, in words for people: without Go's `Get "https://…":` in front,
// and "it took too long to answer" for a timeout.
func Reason(err error) error {
	if errors.Is(err, context.DeadlineExceeded) || os.IsTimeout(err) {
		return errors.New("it took too long to answer")
	}
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err
	}
	return err
}

var errStalled = errors.New("the download stopped receiving anything; try again to carry on from there")

// Progress is called with bytes done and total (total is 0 when unknown).
type Progress func(done, total int64)

// PartDir is the temporary files folder for downloads in progress. When it's "", a download in
// progress sits beside where it's going, as dest+".part".
var PartDir string

// PartFile is where the download in progress for dest is kept. The name comes from dest, so a
// download carries on from where it stopped, even after a restart.
func PartFile(dest string) string {
	if PartDir == "" {
		return dest + ".part"
	}
	abs, err := filepath.Abs(dest)
	if err != nil {
		abs = dest
	}
	sum := sha256.Sum256([]byte(strings.ToLower(abs)))
	name := filepath.Base(dest)
	if len(name) > 80 {
		name = name[:80]
	}
	return filepath.Join(PartDir, hex.EncodeToString(sum[:6])+"-"+name+".part")
}

// StallTime is how long a download may go without receiving anything before it counts as stuck
// (a variable so tests can shorten it).
var StallTime = 2 * time.Minute

var (
	activeMu sync.Mutex
	active   = map[string]chan struct{}{} // part files being written, closed when they're done
)

// claim makes this the only download writing to a part file. A second one (a download cancelled
// and started again straight away, say) waits: two writing at once would mix up the file.
func claim(ctx context.Context, part string) (release func(), err error) {
	for {
		activeMu.Lock()
		busy := active[part]
		if busy == nil {
			ch := make(chan struct{})
			active[part] = ch
			activeMu.Unlock()
			return func() {
				activeMu.Lock()
				delete(active, part)
				activeMu.Unlock()
				close(ch)
			}, nil
		}
		activeMu.Unlock()
		select {
		case <-busy:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

// Verify checks a downloaded file against its published SHA-256 (in hex; "" when none was
// published), and deletes the file if it doesn't match.
func Verify(file, sha string) error {
	if sha == "" {
		return nil
	}
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	h := sha256.New()
	_, err = io.Copy(h, f)
	f.Close()
	if err != nil {
		return err
	}
	if !strings.EqualFold(hex.EncodeToString(h.Sum(nil)), sha) {
		_ = os.Remove(file)
		return fmt.Errorf("%s didn't match its checksum, so it was thrown away; try again", filepath.Base(file))
	}
	return nil
}

// File downloads url to dest. It resumes from the part file (see PartFile) when possible and only
// moves it to dest once complete. headers may carry an Authorization token.
func File(ctx context.Context, url, dest string, headers map[string]string, progress Progress) error {
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	part := PartFile(dest)
	if err := os.MkdirAll(filepath.Dir(part), 0o755); err != nil {
		return err
	}
	release, err := claim(ctx, part)
	if err != nil {
		return err
	}
	defer release()
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	if old := dest + ".part"; old != part {
		// Carry on with a download an older CoffeeTalk started beside the file.
		if _, err := os.Stat(part); os.IsNotExist(err) {
			if _, err := os.Stat(old); err == nil {
				if Move(old, part) != nil {
					part = old
				}
			}
		}
	}
	var have int64
	if st, err := os.Stat(part); err == nil {
		have = st.Size()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", UserAgent)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	if have > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", have))
	}
	resp, err := Client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	flags := os.O_CREATE | os.O_WRONLY
	switch {
	case resp.StatusCode == http.StatusPartialContent && have > 0:
		flags |= os.O_APPEND
	case resp.StatusCode == http.StatusOK:
		have = 0
		flags |= os.O_TRUNC
	case resp.StatusCode == http.StatusRequestedRangeNotSatisfiable && have > 0:
		// The part file is already complete, if it's as long as the file on the server
		// ("Content-Range: bytes */1234"). Otherwise it's from another version: start over next time.
		if size, ok := strings.CutPrefix(resp.Header.Get("Content-Range"), "bytes */"); ok && size != strconv.FormatInt(have, 10) {
			_ = os.Remove(part)
			return errors.New("the file on the server has changed since this download started; try again")
		}
		return Move(part, dest)
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return fmt.Errorf("the server refused the download (%s); this model may need you to accept its license on huggingface.co and add a Hugging Face token in Settings", resp.Status)
	default:
		return fmt.Errorf("download failed: %s", resp.Status)
	}
	total := int64(0)
	if resp.ContentLength > 0 {
		total = have + resp.ContentLength
	}
	f, err := os.OpenFile(part, flags, 0o644)
	if err != nil {
		return err
	}
	buf := make([]byte, 1<<20)
	done := have
	last := time.Time{}
	stuck := time.AfterFunc(StallTime, func() { cancel(errStalled) })
	defer stuck.Stop()
	for {
		n, rerr := resp.Body.Read(buf)
		stuck.Reset(StallTime)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				f.Close()
				return werr
			}
			done += int64(n)
			if progress != nil && time.Since(last) > 250*time.Millisecond {
				progress(done, total)
				last = time.Now()
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			f.Close()
			if errors.Is(context.Cause(ctx), errStalled) {
				return errStalled
			}
			return rerr
		}
	}
	if err := f.Close(); err != nil {
		return err
	}
	if total > 0 && done != total {
		return fmt.Errorf("download ended early (%d of %d bytes); try again to resume", done, total)
	}
	if progress != nil {
		progress(done, total)
	}
	return Move(part, dest)
}

// Move renames a file, or copies it and deletes the original when the two places are on
// different drives (the temporary files folder can be on another drive than the models).
func Move(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	tmp := dst + ".moving"
	out, err := os.Create(tmp)
	if err != nil {
		in.Close()
		return err
	}
	_, err = io.CopyBuffer(out, in, make([]byte, 4<<20))
	in.Close()
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		_ = os.Remove(dst)
		err = os.Rename(tmp, dst)
	}
	if err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("couldn't move the download into place: %w", err)
	}
	return os.Remove(src)
}

// Extract unpacks a .zip or .tar.gz archive into dir, refusing paths that escape it.
func Extract(archive, dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	switch {
	case strings.HasSuffix(archive, ".zip"):
		return extractZip(archive, dir)
	case strings.HasSuffix(archive, ".tar.gz"), strings.HasSuffix(archive, ".tgz"):
		return extractTarGz(archive, dir)
	}
	return errors.New("unknown archive type: " + filepath.Base(archive))
}

func safeJoin(dir, name string) (string, error) {
	p := filepath.Join(dir, filepath.FromSlash(name))
	rel, err := filepath.Rel(dir, p)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", fmt.Errorf("unsafe path in archive: %s", name)
	}
	return p, nil
}

func extractZip(archive, dir string) error {
	zr, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer zr.Close()
	for _, f := range zr.File {
		p, err := safeJoin(dir, f.Name)
		if err != nil {
			return err
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(p, 0o755); err != nil {
				return err
			}
			continue
		}
		if f.Mode()&os.ModeSymlink != 0 {
			continue // no links needed; skipping avoids link tricks
		}
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, f.Mode()|0o644)
		if err != nil {
			rc.Close()
			return err
		}
		_, err = io.Copy(out, rc)
		rc.Close()
		if cerr := out.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func extractTarGz(archive, dir string) error {
	fh, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer fh.Close()
	gz, err := gzip.NewReader(fh)
	if err != nil {
		return err
	}
	tr := tar.NewReader(gz)
	type link struct{ path, target string }
	var links []link
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		p, err := safeJoin(dir, h.Name)
		if err != nil {
			return err
		}
		switch h.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(p, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				return err
			}
			out, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, os.FileMode(h.Mode)|0o644)
			if err != nil {
				return err
			}
			_, err = io.Copy(out, tr)
			if cerr := out.Close(); err == nil {
				err = cerr
			}
			if err != nil {
				return err
			}
		case tar.TypeSymlink:
			// Shared libraries are often linked (libfoo.so -> libfoo.so.1); copy them after the files exist.
			if strings.Contains(h.Linkname, "..") || filepath.IsAbs(h.Linkname) {
				continue
			}
			links = append(links, link{p, filepath.Join(filepath.Dir(p), h.Linkname)})
		}
	}
	for _, l := range links {
		data, err := os.ReadFile(l.target)
		if err != nil {
			continue
		}
		if err := os.WriteFile(l.path, data, 0o755); err != nil {
			return err
		}
	}
	return nil
}
