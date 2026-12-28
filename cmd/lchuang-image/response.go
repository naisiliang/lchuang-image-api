package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"time"
)

// ResponseEvidence contains only bounded, structured diagnostics. No raw error,
// headers, URLs, request payload or credentials are copied into the report.
// The task's status remains unknown until a complete response is verified.
type ResponseEvidence struct {
	Started            string `json:"started"`
	HeadersAt          string `json:"headers_at,omitempty"`
	HeaderMS           int64  `json:"header_ms"`
	BodyMS             int64  `json:"body_ms"`
	SyncCloseMS        int64  `json:"sync_close_ms"`
	CommitMS           int64  `json:"commit_ms"`
	ReceiveMS          int64  `json:"receive_ms"`
	ProcessingMS       int64  `json:"processing_ms"`
	DeclaredBytes      *int64 `json:"declared_bytes,omitempty"`
	ReadBytes          int64  `json:"read_bytes"`
	StoredBytes        int64  `json:"stored_bytes"`
	PartialOnDiskBytes *int64 `json:"partial_on_disk_bytes,omitempty"`
	BodyComplete       bool   `json:"body_complete"`
	PartialSHA256      string `json:"partial_sha256,omitempty"`
	ErrorCode          string `json:"error_code,omitempty"`
	CopyErrorCode      string `json:"copy_error_code,omitempty"`
}

func partialPath(dir, id string) string { return filepath.Join(dir, id, ".response-partial") }
func hasPartial(dir, id string) bool {
	_, e := os.Lstat(partialPath(dir, id))
	return !os.IsNotExist(e)
}
func networkCode(e error, phase string) string {
	var ne net.Error
	if errors.As(e, &ne) && ne.Timeout() {
		return phase + "_timeout"
	}
	if errors.Is(e, io.ErrUnexpectedEOF) {
		return phase + "_unexpected_eof"
	}
	return phase + "_interrupted"
}

// Read at most cap+1 bytes, write at most cap. Separate read failures from
// disk failures; hash only bytes actually written, not bytes merely received.
func copyBoundedResponse(dst io.Writer, src io.Reader, capBytes int64, ev *ResponseEvidence) (string, string) {
	h := sha256.New()
	buf := make([]byte, 32<<10)
	empty := 0
	for {
		remaining := capBytes - ev.ReadBytes + 1
		size := int64(len(buf))
		if size > remaining {
			size = remaining
		}
		n, err := src.Read(buf[:size])
		if n > 0 {
			empty = 0
			ev.ReadBytes += int64(n)
			toWrite := int64(n)
			if toWrite > capBytes-ev.StoredBytes {
				toWrite = capBytes - ev.StoredBytes
			}
			if toWrite > 0 {
				k, we := dst.Write(buf[:toWrite])
				if k > 0 {
					h.Write(buf[:k])
					ev.StoredBytes += int64(k)
				}
				if we != nil || int64(k) != toWrite {
					return hex.EncodeToString(h.Sum(nil)), "storage_write_failed"
				}
			}
			if ev.ReadBytes > capBytes {
				return hex.EncodeToString(h.Sum(nil)), "response_too_large"
			}
		} else {
			empty++
			if empty >= 100 && err == nil {
				return hex.EncodeToString(h.Sum(nil)), "body_no_progress"
			}
		}
		if err == io.EOF {
			return hex.EncodeToString(h.Sum(nil)), ""
		}
		if err != nil {
			return hex.EncodeToString(h.Sum(nil)), networkCode(err, "body")
		}
	}
}

// Only a durably recorded completion marker plus an exact size/hash match
// authorizes promotion. A syntactically valid partial JSON alone is NOT proof.
func verifiedPartial(dir, id string, s State) bool {
	ev := s.Response
	if ev == nil || !ev.BodyComplete || s.RawSHA256 == "" || ev.StoredBytes <= 0 || ev.StoredBytes > maxResponse || ev.ReadBytes != ev.StoredBytes {
		return false
	}
	info, e := os.Lstat(partialPath(dir, id))
	if e != nil || !info.Mode().IsRegular() || info.Size() != ev.StoredBytes {
		return false
	}
	f, e := os.Open(partialPath(dir, id))
	if e != nil {
		return false
	}
	defer f.Close()
	h := sha256.New()
	n, e := io.Copy(h, io.LimitReader(f, maxResponse+1))
	return e == nil && n == ev.StoredBytes && hex.EncodeToString(h.Sum(nil)) == s.RawSHA256
}
func promotePartial(dir, id string, s State) error {
	if _, e := os.Lstat(rawPath(dir, id)); !os.IsNotExist(e) {
		return errors.New("raw response already exists or cannot be inspected")
	}
	if !verifiedPartial(dir, id, s) {
		return errors.New("partial response is not verified complete; no resend")
	}
	if e := os.Rename(partialPath(dir, id), rawPath(dir, id)); e != nil {
		return errors.New("cannot commit verified response; no resend")
	}
	return nil
}
func receiveFailure(dir, id string, s State, code, msg string, start time.Time) error {
	s.Status = "unknown"
	s.Error = msg + "; billing/result unknown; no automatic resend"
	s.Response.ErrorCode = code
	s.Response.ReceiveMS = time.Since(start).Milliseconds()
	if e := putState(dir, id, s); e != nil {
		return errors.New("cannot save response diagnostics; request outcome unknown; no resend")
	}
	return errors.New(s.Error)
}
