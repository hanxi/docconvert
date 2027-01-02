package odf

import (
	"bytes"
	"compress/flate"
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"io"
	"strconv"

	"github.com/hanxi/docconvert/format"
)

var (
	ErrPassword   = format.ErrODFPassword
	ErrEncryption = errors.New("unsupported OpenDocument encryption")
)

// ODF 1.3 part 2 §3.4: encrypted package entries contain DEFLATE data
// inside the cipher. ZIP's uncompressed-size budget only covers ciphertext.
func (d *Document) openManifest(manifest *Node, mime string, password []byte) error {
	encrypted := map[string]*Node{}
	for _, e := range manifest.All("manifest:file-entry") {
		name := e.Get("manifest:full-path")
		if name == "/" && e.Get("manifest:media-type") != mime {
			return ErrInvalid
		}
		if info := e.Child("manifest:encryption-data"); info != nil {
			if len(password) == 0 {
				return ErrPassword
			}
			encrypted[name] = info
		}
	}
	if len(encrypted) == 0 {
		return nil
	}
	read := d.read
	remaining := int64(128 << 20)
	work := 4000000
	start := sha256.Sum256(password)
	d.read = func(name string, limit int64) ([]byte, error) {
		info := encrypted[name]
		if info == nil {
			return read(name, limit)
		}
		if err := d.ctx.Err(); err != nil {
			return nil, err
		}
		raw, err := read(name, limit+65536)
		if err != nil {
			return nil, err
		}
		algo := info.Child("manifest:algorithm")
		kdf := info.Child("manifest:key-derivation")
		keygen := info.Child("manifest:start-key-generation")
		if algo.Get("manifest:algorithm-name") != "http://www.w3.org/2001/04/xmlenc#aes256-cbc" ||
			kdf.Get("manifest:key-derivation-name") != "PBKDF2" || kdf.Get("manifest:key-size") != "32" ||
			keygen.Get("manifest:start-key-generation-name") != "http://www.w3.org/2000/09/xmldsig#sha256" ||
			info.Get("manifest:checksum-type") != "urn:oasis:names:tc:opendocument:xmlns:manifest:1.0#sha256-1k" {
			return nil, ErrEncryption
		}
		count, err := strconv.Atoi(kdf.Get("manifest:iteration-count"))
		if err != nil || count < 1 || count > work {
			return nil, ErrLimit
		}
		work -= count
		salt, err := base64.StdEncoding.DecodeString(kdf.Get("manifest:salt"))
		if err != nil || len(salt) == 0 || len(salt) > 256 {
			return nil, ErrInvalid
		}
		iv, err := base64.StdEncoding.DecodeString(algo.Get("manifest:initialisation-vector"))
		if err != nil || len(iv) != aes.BlockSize || len(raw) == 0 || len(raw)%aes.BlockSize != 0 {
			return nil, ErrInvalid
		}
		check, err := base64.StdEncoding.DecodeString(info.Get("manifest:checksum"))
		if err != nil || len(check) != sha256.Size {
			return nil, ErrInvalid
		}
		key, err := pbkdf2.Key(sha1.New, string(start[:]), salt, count, 32)
		if err != nil {
			return nil, err
		}
		block, err := aes.NewCipher(key)
		clear(key)
		if err != nil {
			return nil, err
		}
		cipher.NewCBCDecrypter(block, iv).CryptBlocks(raw, raw)
		padding := int(raw[len(raw)-1])
		if padding == 0 || padding > aes.BlockSize {
			return nil, ErrPassword
		}
		raw = raw[:len(raw)-padding]
		digest := sha256.Sum256(raw[:min(len(raw), 1024)])
		if subtle.ConstantTimeCompare(digest[:], check) != 1 {
			return nil, ErrPassword
		}
		r := flate.NewReader(bytes.NewReader(raw))
		defer r.Close()
		limit = min(remaining, limit)
		data, err := io.ReadAll(io.LimitReader(r, limit+1))
		remaining -= int64(len(data))
		if int64(len(data)) > limit {
			return nil, ErrLimit
		}
		return data, err
	}
	return nil
}
