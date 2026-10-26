package dicom

import (
	"archive/zip"
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSafePathContainment(t *testing.T) {
	root := t.TempDir()
	inside, err := SafePath(root, "patient_1", "objects", "one.dcm")
	if err != nil {
		t.Fatalf("SafePath inside returned error: %v", err)
	}
	if rel, err := filepath.Rel(root, inside); err != nil || strings.HasPrefix(rel, "..") {
		t.Fatalf("path escaped root: %q (%v)", rel, err)
	}
	for _, parts := range [][]string{{"..", "secret"}, {"patient_1", "..", "secret"}, {"patient_1/../../secret"}, {"C:\\secret"}, {"\\\\server\\share"}} {
		if _, err := SafePath(root, parts...); err == nil {
			t.Errorf("SafePath(%q) accepted traversal", parts)
		}
	}
}

func TestSafePathRejectsSymlink(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	link := filepath.Join(root, "patient_1")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if _, err := SafePath(root, "patient_1", "secret.dcm"); !errors.Is(err, ErrSymlink) {
		t.Fatalf("SafePath symlink error = %v, want ErrSymlink", err)
	}
}

func TestStorageSaveAndResolveRejectsNonDICOM(t *testing.T) {
	storage, err := NewStorage(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := storage.Save(strings.NewReader("not dicom"), 1, ".dcm", 1024); !errors.Is(err, ErrInvalidObject) {
		t.Fatalf("invalid DICOM save error = %v, want ErrInvalidObject", err)
	}
	if _, err := storage.Save(strings.NewReader("not zip"), 1, ".zip", 1024); !errors.Is(err, ErrInvalidObject) {
		t.Fatalf("invalid ZIP save error = %v, want ErrInvalidObject", err)
	}
}

func TestStorageSaveValidatesZIPStructure(t *testing.T) {
	storage, err := NewStorage(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	validEmpty := makeZIP(t, false)
	object, err := storage.Save(bytes.NewReader(validEmpty), 3, ".zip", int64(len(validEmpty)))
	if err != nil {
		t.Fatalf("valid empty ZIP save error = %v", err)
	}
	if object.Size != int64(len(validEmpty)) {
		t.Fatalf("stored empty ZIP size = %d, want %d", object.Size, len(validEmpty))
	}

	validWithEntry := makeZIP(t, true)
	truncatedHeader := []byte("PK\x03\x04")
	corruptCentralDirectory := append([]byte(nil), validWithEntry...)
	centralOffset := bytes.Index(corruptCentralDirectory, []byte("PK\x01\x02"))
	if centralOffset < 0 {
		t.Fatal("test ZIP does not contain a central-directory entry")
	}
	corruptCentralDirectory[centralOffset] = 'X'

	for _, test := range []struct {
		name string
		data []byte
	}{
		{name: "truncated local header", data: truncatedHeader},
		{name: "corrupt central directory", data: corruptCentralDirectory},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := storage.Save(bytes.NewReader(test.data), 3, ".zip", int64(len(test.data))); !errors.Is(err, ErrInvalidObject) {
				t.Fatalf("invalid ZIP save error = %v, want ErrInvalidObject", err)
			}
			patientRoot := filepath.Join(storage.root, "patient_3")
			entries, err := os.ReadDir(patientRoot)
			if err == nil && len(entries) != 1 {
				t.Fatalf("invalid ZIP created %d patient objects, want no additional object", len(entries))
			}
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("inspect patient object directory: %v", err)
			}
		})
	}
}

func makeZIP(t *testing.T, withEntry bool) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	if withEntry {
		entry, err := writer.Create("image.dcm")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write([]byte("not a DICOM payload")); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func TestStorageSaveCreatesRandomContainedObject(t *testing.T) {
	storage, err := NewStorage(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dicom := make([]byte, 132)
	copy(dicom[128:], []byte("DICM"))
	object, err := storage.Save(strings.NewReader(string(dicom)), 7, ".dcm", 1024)
	if err != nil {
		t.Fatalf("Save returned error: %v", err)
	}
	if object.RelativePath == "" || filepath.IsAbs(object.RelativePath) || strings.Contains(object.RelativePath, "..") {
		t.Fatalf("unsafe relative path: %q", object.RelativePath)
	}
	resolved, err := storage.Resolve(object.RelativePath)
	if err != nil {
		t.Fatalf("Resolve returned error: %v", err)
	}
	info, err := os.Stat(resolved)
	if err != nil || info.Size() != int64(len(dicom)) {
		t.Fatalf("stored object stat = %+v, err=%v", info, err)
	}
	if err := storage.Remove(object.RelativePath); err != nil {
		t.Fatalf("Remove returned error: %v", err)
	}
	if _, err := os.Stat(resolved); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("object remains after Remove: %v", err)
	}
}
