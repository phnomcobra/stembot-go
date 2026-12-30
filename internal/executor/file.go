// Package executor implements file I/O, subprocess execution, and the
// encrypted HTTP agent client, mirroring stembot-rust's executor module.
package executor

import (
	"bytes"
	"compress/zlib"
	"crypto/md5"
	"encoding/base64"
	"fmt"
	"io"
	"os"

	"github.com/phnomcobra/stembot-go/internal/models"
)

// ── Helpers ──────────────────────────────────────────────────────────────────

func md5hex(data []byte) string {
	sum := md5.Sum(data)
	return fmt.Sprintf("%x", sum)
}

func zlibCompress(data []byte) ([]byte, error) {
	var buf bytes.Buffer
	w, err := zlib.NewWriterLevel(&buf, zlib.BestCompression) // level 9
	if err != nil {
		return nil, err
	}
	if _, err := w.Write(data); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func zlibDecompress(data []byte) ([]byte, error) {
	r, err := zlib.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return io.ReadAll(r)
}

func ptrString(s string) *string { return &s }
func ptrInt64(i int64) *int64    { return &i }

// ── Public API ───────────────────────────────────────────────────────────────

// LoadFileToForm reads a file from disk and populates form with compressed,
// base64-encoded, checksummed data (or an error).
func LoadFileToForm(form models.LoadFile) models.LoadFile {
	data, err := os.ReadFile(form.Path)
	if err != nil {
		form.B64zlib, form.Size, form.Md5sum = nil, nil, nil
		form.Error = ptrString(err.Error())
		return form
	}
	form.Size = ptrInt64(int64(len(data)))
	form.Md5sum = ptrString(md5hex(data))
	compressed, err := zlibCompress(data)
	if err != nil {
		form.B64zlib, form.Size, form.Md5sum = nil, nil, nil
		form.Error = ptrString(err.Error())
		return form
	}
	form.B64zlib = ptrString(base64.StdEncoding.EncodeToString(compressed))
	form.Error = nil
	return form
}

// LoadBytesFromForm extracts and decompresses file data from form, verifying
// its MD5 checksum if present.
func LoadBytesFromForm(form models.LoadFile) ([]byte, error) {
	if form.Error != nil {
		return nil, fmt.Errorf("form has error: %s", *form.Error)
	}
	if form.B64zlib == nil {
		return nil, fmt.Errorf("b64zlib is None")
	}
	compressed, err := base64.StdEncoding.DecodeString(*form.B64zlib)
	if err != nil {
		return nil, err
	}
	data, err := zlibDecompress(compressed)
	if err != nil {
		return nil, err
	}
	if form.Md5sum != nil {
		actual := md5hex(data)
		if actual != *form.Md5sum {
			return nil, fmt.Errorf("MD5 mismatch: expected %s, got %s", *form.Md5sum, actual)
		}
	}
	return data, nil
}

// LoadFormFromBytes creates a WriteFile form from raw bytes.
func LoadFormFromBytes(data []byte) (models.WriteFile, error) {
	compressed, err := zlibCompress(data)
	if err != nil {
		return models.WriteFile{}, err
	}
	return models.WriteFile{
		B64zlib: base64.StdEncoding.EncodeToString(compressed),
		Md5sum:  ptrString(md5hex(data)),
		Size:    ptrInt64(int64(len(data))),
		Path:    ":memory:",
	}, nil
}

// WriteFileFromForm writes file data from form to disk, returning the
// (possibly updated) form with b64zlib cleared on success or Error set on
// failure.
func WriteFileFromForm(form models.WriteFile) models.WriteFile {
	if err := writeInner(form); err != nil {
		form.Error = ptrString(err.Error())
		return form
	}
	form.Error = nil
	form.B64zlib = ""
	return form
}

func writeInner(form models.WriteFile) error {
	compressed, err := base64.StdEncoding.DecodeString(form.B64zlib)
	if err != nil {
		return err
	}
	data, err := zlibDecompress(compressed)
	if err != nil {
		return err
	}

	if form.Md5sum != nil {
		actual := md5hex(data)
		if actual != *form.Md5sum {
			return fmt.Errorf("MD5 mismatch before write: expected %s, got %s", *form.Md5sum, actual)
		}
	}

	if err := os.WriteFile(form.Path, data, 0o644); err != nil {
		return err
	}

	if form.Md5sum != nil {
		written, err := os.ReadFile(form.Path)
		if err != nil {
			return err
		}
		actual := md5hex(written)
		if actual != *form.Md5sum {
			return fmt.Errorf("MD5 mismatch after write: expected %s, got %s", *form.Md5sum, actual)
		}
	}
	return nil
}
