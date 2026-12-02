package vm

import (
	"archive/tar"
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"charm.land/log/v2"
	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/name"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/remote"
)

type VmData struct {
	tmpdir string
	rootfs string
	initfs string
	cfg    *v1.ConfigFile
}

func MakeVmData() (*VmData, error) {
	tmpdir, err := os.MkdirTemp("data", "vm-*")
	if err != nil {
		return nil, fmt.Errorf("creating tempdir: %w", err)
	}

	ref, err := name.ParseReference("alpine:latest")
	if err != nil {
		return nil, fmt.Errorf("parsing reference: %w", err)
	}

	img, err := remote.Image(ref, remote.WithAuthFromKeychain(authn.DefaultKeychain))
	if err != nil {
		return nil, fmt.Errorf("fetching image: %w", err)
	}

	cfg, err := img.ConfigFile()
	if err != nil {
		return nil, fmt.Errorf("getting config: %w", err)
	}

	imgReader := mutate.Extract(img)
	defer imgReader.Close()

	rootfs := filepath.Join(tmpdir, "root.ext4")

	if err := makeExt4(rootfs, 1<<30, imgReader); err != nil {
		return nil, fmt.Errorf("making rootfs: %w", err)
	}

	initReader, err := makeInitTar()
	if err != nil {
		return nil, fmt.Errorf("making init tar: %w", err)
	}

	initfs := filepath.Join(tmpdir, "init.ext4")

	if err := makeExt4(initfs, 8*1<<20, initReader); err != nil {
		return nil, fmt.Errorf("making initfs: %w", err)
	}

	return &VmData{tmpdir, rootfs, initfs, cfg}, nil
}

func (v *VmData) Cleanup() {
	if err := os.RemoveAll(v.tmpdir); err != nil {
		log.Error("Deleting tempdir", "error", err)
	}
}

func makeInitTar() (io.Reader, error) {
	var initBuf bytes.Buffer

	initTw := tar.NewWriter(&initBuf)
	zeroTime := time.Unix(0, 0)

	if err := initTw.WriteHeader(&tar.Header{
		Typeflag: tar.TypeDir,
		Name:     "clowder/",
		Mode:     0o755,
		ModTime:  zeroTime,
	}); err != nil {
		return nil, fmt.Errorf("writing dir header: %w", err)
	}

	if err := initTw.WriteHeader(&tar.Header{
		Typeflag: tar.TypeReg,
		Name:     "clowder/init",
		Mode:     0o755,
		Size:     int64(len(initBinary)),
		ModTime:  zeroTime,
	}); err != nil {
		return nil, fmt.Errorf("writing init header: %w", err)
	}

	if _, err := initTw.Write(initBinary); err != nil {
		return nil, fmt.Errorf("writing init: %w", err)
	}

	if err := initTw.Close(); err != nil {
		return nil, fmt.Errorf("closing init tar: %w", err)
	}

	return &initBuf, nil
}

func makeExt4(path string, size int64, tarStream io.Reader) error {
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("creating ext4: %w", err)
	}
	defer f.Close()

	if err := f.Truncate(size); err != nil {
		return fmt.Errorf("truncating ext4: %w", err)
	}

	mkfsInit := exec.Command("mkfs.ext4", "-d", "-", path)
	mkfsInit.Stdin = tarStream
	mkfsInit.Stdout = os.Stdout
	mkfsInit.Stderr = os.Stderr

	if err := mkfsInit.Run(); err != nil {
		return fmt.Errorf("extracting ext4: %w", err)
	}

	return nil
}
