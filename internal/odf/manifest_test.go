package odf

import (
	"bytes"
	"compress/flate"
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"testing"
)

// Use a new password for each test run. No credentials or decrypted files
// need to be stored with the regression corpus.
func TestPasswordProtectedPackage(t *testing.T) {
	password := []byte(rand.Text())
	start := sha256.Sum256(password)
	var iv, salt [aes.BlockSize]byte
	rand.Read(iv[:])
	rand.Read(salt[:])
	var buf bytes.Buffer
	w, err := flate.NewWriter(&buf, flate.DefaultCompression)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = w.Write([]byte(documentStart + officeText)); err != nil {
		t.Fatal(err)
	}
	if err = w.Close(); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(buf.Bytes()[:min(buf.Len(), 1024)])
	n := aes.BlockSize - buf.Len()%aes.BlockSize
	buf.Write(make([]byte, n-1))
	buf.WriteByte(byte(n))
	key, err := pbkdf2.Key(sha1.New, string(start[:]), salt[:], 1024, 32)
	if err != nil {
		t.Fatal(err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	cipher.NewCBCEncrypter(block, iv[:]).CryptBlocks(buf.Bytes(), buf.Bytes())
	b64 := base64.StdEncoding.EncodeToString
	manifest := fmt.Sprintf(`<m:manifest xmlns:m="urn:oasis:names:tc:opendocument:xmlns:manifest:1.0">
 <m:file-entry m:full-path="content.xml">
  <m:encryption-data m:checksum-type="urn:oasis:names:tc:opendocument:xmlns:manifest:1.0#sha256-1k" m:checksum="%s">
  <m:algorithm m:algorithm-name="http://www.w3.org/2001/04/xmlenc#aes256-cbc" m:initialisation-vector="%s"/>
  <m:start-key-generation m:start-key-generation-name="http://www.w3.org/2000/09/xmldsig#sha256"/>
  <m:key-derivation m:key-derivation-name="PBKDF2" m:iteration-count="1024" m:key-size="32" m:salt="%s"/>
  </m:encryption-data>
 </m:file-entry></m:manifest>`, b64(sum[:]), b64(iv[:]), b64(salt[:]))
	p := parts{"content.xml": buf.String(), "META-INF/manifest.xml": manifest}
	for _, bad := range [][]byte{nil, []byte(rand.Text())} {
		if _, err := Open(t.Context(), "odt", p.read, bad); !errors.Is(err, ErrPassword) {
			t.Fatalf("password error = %v", err)
		}
	}
	d, err := Open(t.Context(), "odt", p.read, password)
	if err != nil || d.Body.Child("text:p").Text() != "one   two\tthree\nfour" {
		t.Fatalf("failed to load document: %v", err)
	}
}
