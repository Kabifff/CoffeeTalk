// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package server

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"io"
	"sync"

	"golang.org/x/crypto/argon2"
)

// A backup is an ordinary zip file. With a password, the zip is encrypted whole:
//
//	"CTBACKUP" | 1 | 16 bytes of salt | pieces
//
// The key is made from the password and the salt with Argon2id. Each piece is 64 KB of the zip (the
// last one may be shorter, or empty) sealed with AES-256-GCM. Its nonce is its number and whether
// it's the last, so pieces can't be swapped, dropped or cut off without that being noticed. Pieces
// are opened one at a time where they're needed, so the plain zip is never written to disk.
const (
	lockedMagic  = "CTBACKUP"
	lockedHeader = len(lockedMagic) + 1 + 16
	pieceSize    = 64 << 10
	pieceSealed  = pieceSize + 16
)

var errBackupPassword = errors.New("that password doesn't open this backup")

func backupCipher(password string, salt []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(argon2.IDKey([]byte(password), salt, 3, 64*1024, 2, 32))
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func pieceNonce(n int64, last bool) []byte {
	b := make([]byte, 12)
	binary.BigEndian.PutUint64(b, uint64(n))
	if last {
		b[11] = 1
	}
	return b
}

// sealer encrypts what's written to it. Close writes the last piece (and doesn't close w).
type sealer struct {
	w      io.Writer
	aead   cipher.AEAD
	header []byte
	buf    []byte
	n      int64
}

func newSealer(w io.Writer, password string) (*sealer, error) {
	header := append([]byte(lockedMagic), 1)
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	header = append(header, salt...)
	aead, err := backupCipher(password, salt)
	if err != nil {
		return nil, err
	}
	if _, err := w.Write(header); err != nil {
		return nil, err
	}
	return &sealer{w: w, aead: aead, header: header, buf: make([]byte, 0, pieceSize)}, nil
}

func (s *sealer) flush(last bool) error {
	_, err := s.w.Write(s.aead.Seal(nil, pieceNonce(s.n, last), s.buf, s.header))
	s.n++
	s.buf = s.buf[:0]
	return err
}

func (s *sealer) Write(p []byte) (int, error) {
	done := 0
	for len(p) > 0 {
		if len(s.buf) == pieceSize {
			if err := s.flush(false); err != nil {
				return done, err
			}
		}
		n := min(len(p), pieceSize-len(s.buf))
		s.buf = append(s.buf, p[:n]...)
		p, done = p[n:], done+n
	}
	return done, nil
}

func (s *sealer) Close() error { return s.flush(true) }

// opener reads an encrypted backup as if it were the zip inside.
type opener struct {
	r      io.ReaderAt
	aead   cipher.AEAD
	header []byte
	pieces int64
	size   int64 // of the zip

	mu    sync.Mutex
	at    int64 // which piece plain holds, or -1
	plain []byte
}

func newOpener(r io.ReaderAt, size int64, password string) (*opener, error) {
	header := make([]byte, lockedHeader)
	if _, err := r.ReadAt(header, 0); err != nil {
		return nil, errors.New("this backup is cut short")
	}
	if header[len(lockedMagic)] != 1 {
		return nil, errNewerBackup
	}
	body := size - int64(lockedHeader)
	o := &opener{r: r, header: header, pieces: (body + pieceSealed - 1) / pieceSealed, at: -1}
	o.size = body - o.pieces*16
	if o.pieces < 1 || o.size < 0 {
		return nil, errors.New("this backup is cut short")
	}
	var err error
	if o.aead, err = backupCipher(password, header[len(lockedMagic)+1:]); err != nil {
		return nil, err
	}
	if err := o.load(0); err != nil {
		return nil, errBackupPassword
	}
	return o, nil
}

func (o *opener) load(n int64) error {
	if o.at == n {
		return nil
	}
	off := int64(lockedHeader) + n*pieceSealed
	box := make([]byte, min(pieceSealed, int64(lockedHeader)+o.size+o.pieces*16-off))
	if _, err := o.r.ReadAt(box, off); err != nil && err != io.EOF {
		return err
	}
	plain, err := o.aead.Open(box[:0], pieceNonce(n, n == o.pieces-1), box, o.header)
	if err != nil {
		return errors.New("this backup is damaged")
	}
	o.at, o.plain = n, plain
	return nil
}

func (o *opener) ReadAt(p []byte, off int64) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	done := 0
	for done < len(p) {
		if off >= o.size {
			return done, io.EOF
		}
		if err := o.load(off / pieceSize); err != nil {
			return done, err
		}
		n := copy(p[done:], o.plain[off%pieceSize:])
		done, off = done+n, off+int64(n)
	}
	return done, nil
}
