package executor

import (
	"encoding/base64"
	"testing"

	"github.com/phnomcobra/stembot-go/internal/models"
)

// Canonical fixtures — must match Rust/Python's test_file.py / file.rs tests.
const (
	testData    = "hello, stembot!"
	testMD5Sum  = "799be59fc7ab5d892640daa270a9715b"
	testB64zlib = "eNrLSM3JyddRKC5JzU3KL1EEACz3BYA="
	testSize    = 15
)

func TestMd5hexCanonical(t *testing.T) {
	if got := md5hex([]byte(testData)); got != testMD5Sum {
		t.Fatalf("got %s want %s", got, testMD5Sum)
	}
}

func TestDecompressCanonical(t *testing.T) {
	compressed, err := base64.StdEncoding.DecodeString(testB64zlib)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	data, err := zlibDecompress(compressed)
	if err != nil {
		t.Fatalf("decompress: %v", err)
	}
	if string(data) != testData {
		t.Fatalf("got %q want %q", data, testData)
	}
}

func TestCompressDecompressRoundtrip(t *testing.T) {
	compressed, err := zlibCompress([]byte(testData))
	if err != nil {
		t.Fatalf("compress: %v", err)
	}
	recovered, err := zlibDecompress(compressed)
	if err != nil {
		t.Fatalf("decompress: %v", err)
	}
	if string(recovered) != testData {
		t.Fatalf("got %q want %q", recovered, testData)
	}
}

func TestLoadFormFromBytes(t *testing.T) {
	form, err := LoadFormFromBytes([]byte(testData))
	if err != nil {
		t.Fatalf("LoadFormFromBytes: %v", err)
	}
	if form.Md5sum == nil || *form.Md5sum != testMD5Sum {
		t.Fatalf("md5sum mismatch: %v", form.Md5sum)
	}
	if form.Size == nil || *form.Size != testSize {
		t.Fatalf("size mismatch: %v", form.Size)
	}
	if form.Path != ":memory:" {
		t.Fatalf("expected :memory:, got %q", form.Path)
	}

	// Cross-decode with the canonical fixture to ensure wire compatibility,
	// even if the exact deflate bit-stream differs from flate2's output.
	decoded, err := base64.StdEncoding.DecodeString(form.B64zlib)
	if err != nil {
		t.Fatalf("decode own output: %v", err)
	}
	data, err := zlibDecompress(decoded)
	if err != nil {
		t.Fatalf("decompress own output: %v", err)
	}
	if string(data) != testData {
		t.Fatalf("round trip mismatch: got %q want %q", data, testData)
	}
}

func TestLoadBytesFromFormRejectsMd5Mismatch(t *testing.T) {
	writeForm, err := LoadFormFromBytes([]byte(testData))
	if err != nil {
		t.Fatalf("LoadFormFromBytes: %v", err)
	}
	bad := "00000000000000000000000000000000"
	loadForm := models.LoadFile{B64zlib: &writeForm.B64zlib, Md5sum: &bad}
	if _, err := LoadBytesFromForm(loadForm); err == nil {
		t.Fatalf("expected MD5 mismatch error")
	}
}

func TestWriteAndLoadFileRoundTrip(t *testing.T) {
	path := t.TempDir() + "/out.txt"
	writeForm, err := LoadFormFromBytes([]byte(testData))
	if err != nil {
		t.Fatalf("LoadFormFromBytes: %v", err)
	}
	writeForm.Path = path
	result := WriteFileFromForm(writeForm)
	if result.Error != nil {
		t.Fatalf("WriteFileFromForm error: %s", *result.Error)
	}

	loadForm := models.LoadFile{Path: path}
	loaded := LoadFileToForm(loadForm)
	if loaded.Error != nil {
		t.Fatalf("LoadFileToForm error: %s", *loaded.Error)
	}
	data, err := LoadBytesFromForm(loaded)
	if err != nil {
		t.Fatalf("LoadBytesFromForm: %v", err)
	}
	if string(data) != testData {
		t.Fatalf("got %q want %q", data, testData)
	}
}
