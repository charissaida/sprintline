// Package storage menyimpan berkas lampiran di disk.
package storage

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// Disk menyimpan setiap berkas dengan nama acak buatan server, bukan nama dari pengguna.
type Disk struct{ dir string }

func New(dir string) Disk { return Disk{dir} }

func (d Disk) Save(key string, r io.Reader) (int64, error) {
	if err := os.MkdirAll(d.dir, 0o700); err != nil {
		return 0, err
	}
	f, err := os.OpenFile(filepath.Join(d.dir, key), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return 0, err
	}
	n, err := io.Copy(f, r)
	if err = errors.Join(err, f.Close()); err != nil {
		os.Remove(f.Name())
	}
	return n, err
}

func (d Disk) Open(key string) (*os.File, error) { return os.Open(filepath.Join(d.dir, key)) }

// Delete aman diulang: berkas yang sudah tidak ada dianggap berhasil dihapus.
func (d Disk) Delete(key string) error {
	err := os.Remove(filepath.Join(d.dir, key))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}
