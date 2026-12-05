package media

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func testImageFile(t *testing.T, name string, width, height int) (*os.File, *multipart.FileHeader) {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.Set(x, y, color.NRGBA{R: 30, G: 100, B: 80, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	file, err := os.CreateTemp(t.TempDir(), "upload-*.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write(buf.Bytes()); err != nil {
		t.Fatal(err)
	}
	if _, err := file.Seek(0, 0); err != nil {
		t.Fatal(err)
	}
	return file, &multipart.FileHeader{Filename: name, Size: int64(buf.Len())}
}

func TestSaveImageCreatesVariants(t *testing.T) {
	manager, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	file, header := testImageFile(t, "screen.png", 800, 600)
	defer file.Close()
	result, err := manager.SaveImage(header, file, 5<<20, time.Date(2026, 11, 14, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if result.URL == "" || len(result.Variants) != 2 {
		t.Fatalf("unexpected variants: %#v", result)
	}
	for _, public := range result.Variants {
		path := filepath.Join(manager.Root(), filepath.FromSlash(public[len("/media/"):]))
		if stat, err := os.Stat(path); err != nil || !stat.Mode().IsRegular() {
			t.Fatalf("variant not written: %s", public)
		}
	}
}

func TestAttachmentValidationAndLifecycle(t *testing.T) {
	manager, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	payload := []byte("PK\x03\x04hello")
	file, err := os.CreateTemp(t.TempDir(), "file-*.zip")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write(payload); err != nil {
		t.Fatal(err)
	}
	if _, err := file.Seek(0, 0); err != nil {
		t.Fatal(err)
	}
	header := &multipart.FileHeader{Filename: "guide.zip", Size: int64(len(payload))}
	saved, original, err := manager.SaveAttachment(header, file, 10<<20)
	file.Close()
	if err != nil {
		t.Fatal(err)
	}
	if original != "guide.zip" || saved.Size != int64(len(payload)) {
		t.Fatalf("unexpected saved metadata: %#v %q", saved, original)
	}
	opened, err := manager.OpenAttachment(saved.StoredName)
	if err != nil {
		t.Fatal(err)
	}
	opened.Close()
	if err := manager.DeleteAttachment(saved.StoredName); err != nil {
		t.Fatal(err)
	}
}

func TestAttachmentRejectsDangerousExtension(t *testing.T) {
	manager, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	file, err := os.CreateTemp(t.TempDir(), "file-*.html")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	_, _ = file.WriteString("<script>alert(1)</script>")
	_, _ = file.Seek(0, 0)
	header := &multipart.FileHeader{Filename: "payload.html", Size: 25}
	if _, _, err := manager.SaveAttachment(header, file, 1<<20); err == nil {
		t.Fatal("html attachment should be rejected")
	}
}
