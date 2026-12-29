package main

import (
	"archive/zip"
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func pb(num uint64, data []byte) []byte {
	b := binary.AppendUvarint(nil, num<<3|2)
	b = binary.AppendUvarint(b, uint64(len(data)))
	return append(b, data...)
}

func testZip(t *testing.T, files map[string]string) []byte {
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for name, body := range files {
		f, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		f.Write([]byte(body))
	}
	w.Close()
	return buf.Bytes()
}

func testCRX(t *testing.T, archive []byte) ([]byte, string) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	pub, _ := x509.MarshalPKIXPublicKey(&key.PublicKey)
	sum := sha256.Sum256(pub)
	signed := pb(1, sum[:16])
	msg := append([]byte("CRX3 SignedData\x00"), binary.LittleEndian.AppendUint32(nil, uint32(len(signed)))...)
	msg = append(append(msg, signed...), archive...)
	digest := sha256.Sum256(msg)
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	header := append(pb(2, append(pb(1, pub), pb(2, sig)...)), pb(10000, signed)...)
	out := append([]byte("Cr24"), binary.LittleEndian.AppendUint32(nil, 3)...)
	out = binary.LittleEndian.AppendUint32(out, uint32(len(header)))
	return append(append(out, header...), archive...), extensionIDFromKey(pub)
}

func TestVerifyCRX(t *testing.T) {
	crx, id := testCRX(t, testZip(t, map[string]string{"manifest.json": `{"manifest_version":3,"name":"a"}`, "_metadata/x": "1", "js/a.js": "1"}))
	archive, pub, err := verifyCRX(crx, id)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := unpackExtension(archive, dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "_metadata")); err == nil {
		t.Fatal("_metadata was extracted")
	}
	if err := setManifestKey(dir, pub); err != nil {
		t.Fatal(err)
	}
	if _, _, err := verifyCRX(crx, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"); err == nil {
		t.Fatal("wrong id accepted")
	}
	crx[len(crx)-1] ^= 1
	if _, _, err := verifyCRX(crx, id); err == nil {
		t.Fatal("tampered archive accepted")
	}
	for _, n := range []int{0, 11, 20, 100} {
		if _, _, err := verifyCRX(crx[:n], id); err == nil {
			t.Fatal("truncated accepted")
		}
	}
}

func TestUnpackRejectsTraversal(t *testing.T) {
	for _, name := range []string{"../evil", "a/../../evil", "/abs", "c:/x", `..\evil`} {
		if err := unpackExtension(testZip(t, map[string]string{name: "x"}), t.TempDir()); err == nil {
			t.Fatalf("accepted %q", name)
		}
	}
}

func TestParseStoreInput(t *testing.T) {
	id := "ddkjiahejlhfcafbddmgiahcphecmpfh"
	cases := map[string]string{
		id: "",
		"https://chromewebstore.google.com/detail/name/" + id + "?hl=ja": storeChrome,
		"https://chrome.google.com/webstore/detail/name/" + id:           storeChrome,
		"https://microsoftedge.microsoft.com/addons/detail/name/" + id:   storeEdge,
	}
	for in, want := range cases {
		store, got, ok := parseStoreInput(in)
		if !ok || got != id || store != want {
			t.Fatal(in, store, got, ok)
		}
	}
	for _, in := range []string{"", "https://example.com/detail/" + id, "http://chromewebstore.google.com/detail/x/" + id, "abc"} {
		if _, _, ok := parseStoreInput(in); ok {
			t.Fatal("accepted", in)
		}
	}
}
