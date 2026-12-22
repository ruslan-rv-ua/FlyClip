package main

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strings"
)

// Every line of a clipboard exchange, in both directions, is a frame (decision-5):
//
//	FC2:<base64(nonce || ciphertext || tag)>\n
//
// It is encrypted with AES-256-GCM under the key SHA-256(token) and a random nonce. The additional
// data is the nonce of the frame before it on the same connection, and nothing for the first one.
// So a recorded frame can't be opened on another connection or at another place of the same one.
// Only a first frame can, and that is why the first request may be nothing but a ping.
const (
	framePrefix    = "FC2:"
	frameNonceSize = 12
	frameTagSize   = 16
)

var (
	errBlankToken     = errors.New("blank token")
	errFrameNotOpened = errors.New("frame can't be decrypted")
)

// maxFrameSize is the length of the longest frame, without '\n', that holds maxPayload bytes.
func maxFrameSize(maxPayload int) int {
	return len(framePrefix) + base64.StdEncoding.EncodedLen(frameNonceSize+maxPayload+frameTagSize)
}

// frameCipher encrypts and decrypts the frames of one connection in the order they are sent.
type frameCipher struct {
	aead cipher.AEAD
	prev []byte // nonce of the previous frame, sent or received
}

func newFrameCipher(token string) (*frameCipher, error) {
	if strings.TrimSpace(token) == "" {
		return nil, errBlankToken
	}
	key := sha256.Sum256([]byte(token))
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &frameCipher{aead: aead}, nil
}

// seal encrypts payload into the next frame, without '\n'.
func (c *frameCipher) seal(payload []byte) []byte {
	nonce := make([]byte, frameNonceSize)
	_, _ = rand.Read(nonce) // never fails: crypto/rand stops the program instead
	return c.sealWithNonce(nonce, payload)
}

func (c *frameCipher) sealWithNonce(nonce, payload []byte) []byte {
	sealed := make([]byte, 0, len(nonce)+len(payload)+frameTagSize)
	sealed = c.aead.Seal(append(sealed, nonce...), nonce, payload, c.prev)
	c.prev = nonce
	return base64.StdEncoding.AppendEncode([]byte(framePrefix), sealed)
}

// open decrypts the next frame. A frame that does not fit leaves the cipher as it was.
func (c *frameCipher) open(frame []byte) ([]byte, error) {
	encoded, ok := bytes.CutPrefix(frame, []byte(framePrefix))
	if !ok {
		return nil, errFrameNotOpened
	}
	sealed, err := base64.StdEncoding.AppendDecode(nil, encoded)
	if err != nil || len(sealed) < frameNonceSize+frameTagSize {
		return nil, errFrameNotOpened
	}
	nonce := sealed[:frameNonceSize]
	payload, err := c.aead.Open(nil, nonce, sealed[frameNonceSize:], c.prev)
	if err != nil {
		return nil, errFrameNotOpened
	}
	c.prev = nonce
	return payload, nil
}
