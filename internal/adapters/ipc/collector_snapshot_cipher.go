package ipc

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

const sealedChunkOverhead = 12 + 16

type collectorSnapshotCipher struct {
	key [32]byte
}

func newCollectorSnapshotCipher() *collectorSnapshotCipher {
	c := &collectorSnapshotCipher{}
	// ignored: crypto/rand fills the buffer or terminates on entropy failure.
	_, _ = rand.Read(c.key[:])
	return c
}

func (c *collectorSnapshotCipher) aead() (cipher.AEAD, error) {
	block, err := aes.NewCipher(c.key[:])
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}

func snapshotChunkAAD(number int, offset int64) []byte {
	var position [16]byte
	binary.BigEndian.PutUint64(position[:8], uint64(number))
	binary.BigEndian.PutUint64(position[8:], uint64(offset))
	return position[:]
}

func snapshotCipherPath(directory string, number int) string {
	return filepath.Join(directory, fmt.Sprintf("%03d.cipher", number))
}

func (c *collectorSnapshotCipher) encryptFile(source, directory string, number int) error {
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(snapshotCipherPath(directory, number), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	err = c.encryptChunks(in, out, number)
	closeErr := out.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Remove(source)
}

func (c *collectorSnapshotCipher) encryptChunks(in io.Reader, out io.Writer, number int) error {
	aead, err := c.aead()
	if err != nil {
		return err
	}
	buf := make([]byte, CollectorChunkBytes)
	defer clear(buf)
	for offset := int64(0); ; offset += CollectorChunkBytes {
		n, err := io.ReadFull(in, buf)
		if err == io.EOF {
			return nil
		}
		if err != nil && err != io.ErrUnexpectedEOF {
			return err
		}
		sealed := aead.Seal(nil, nil, buf[:n], snapshotChunkAAD(number, offset))
		// ignored: an incomplete file write returns an error.
		if _, err := out.Write(sealed); err != nil {
			return err
		}
	}
}

func (c *collectorSnapshotCipher) decryptChunk(directory string, number int, offset, size int64) ([]byte, error) {
	in, err := os.Open(snapshotCipherPath(directory, number))
	if err != nil {
		return nil, err
	}
	defer in.Close()
	aead, err := c.aead()
	if err != nil {
		return nil, err
	}
	sealed := make([]byte, size+sealedChunkOverhead)
	position := (offset / CollectorChunkBytes) * (CollectorChunkBytes + sealedChunkOverhead)
	// ignored: the fixed-size chunk must be completely read.
	if _, err := in.ReadAt(sealed, position); err != nil {
		return nil, err
	}
	return aead.Open(nil, nil, sealed, snapshotChunkAAD(number, offset))
}
