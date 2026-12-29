package main

import (
	"archive/zip"
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	maxCRXBytes       = 64 << 20
	maxUnpackedBytes  = 256 << 20
	maxUnpackedFiles  = 6000
	maxCRXHeaderBytes = 1 << 18
)

var (
	storeIDPattern = regexp.MustCompile(`^[a-p]{32}$`)
	errCRXFormat   = errors.New("crx: invalid format")
	errCRXSign     = errors.New("crx: signature does not match")
)

const (
	storeChrome = "chrome"
	storeEdge   = "edge"
)

func parseStoreInput(s string) (store, id string, ok bool) {
	s = strings.TrimSpace(s)
	if storeIDPattern.MatchString(s) {
		return "", s, true
	}
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" {
		return "", "", false
	}
	path := strings.Trim(u.Path, "/")
	switch strings.ToLower(u.Hostname()) {
	case "chromewebstore.google.com":
		if strings.HasPrefix(path, "detail/") {
			store = storeChrome
		}
	case "chrome.google.com":
		if strings.HasPrefix(path, "webstore/detail/") {
			store = storeChrome
		}
	case "microsoftedge.microsoft.com":
		if strings.Contains("/"+path, "/addons/detail/") {
			store = storeEdge
		}
	}
	if store == "" {
		return "", "", false
	}
	parts := strings.Split(path, "/")
	id = parts[len(parts)-1]
	if !storeIDPattern.MatchString(id) {
		return "", "", false
	}
	return store, id, true
}

func crxDownloadURL(store, id string) string {
	if store == storeEdge {
		return "https://edge.microsoft.com/extensionwebstorebase/v1/crx?response=redirect&x=id%3D" + id + "%26installsource%3Dondemand%26uc"
	}
	return "https://clients2.google.com/service/update2/crx?response=redirect&prodversion=9999.0.9999.0&acceptformat=crx3&x=id%3D" + id + "%26uc"
}

func extensionIDFromKey(pub []byte) string {
	sum := sha256.Sum256(pub)
	out := make([]byte, 0, 32)
	for _, b := range sum[:16] {
		out = append(out, 'a'+b>>4, 'a'+b&15)
	}
	return string(out)
}

type protoField struct {
	num  uint64
	data []byte
}

func protoFields(b []byte) ([]protoField, error) {
	var out []protoField
	for len(b) > 0 {
		tag, n := binary.Uvarint(b)
		if n <= 0 || tag&7 != 2 {
			return nil, errCRXFormat
		}
		b = b[n:]
		size, n := binary.Uvarint(b)
		if n <= 0 || size > uint64(len(b)-n) {
			return nil, errCRXFormat
		}
		out = append(out, protoField{tag >> 3, b[n : n+int(size)]})
		b = b[n+int(size):]
	}
	return out, nil
}

func verifyCRX(data []byte, id string) (archive, pub []byte, err error) {
	if len(data) < 12 || string(data[:4]) != "Cr24" || binary.LittleEndian.Uint32(data[4:]) != 3 {
		return nil, nil, errCRXFormat
	}
	n := binary.LittleEndian.Uint32(data[8:])
	if n > maxCRXHeaderBytes || uint64(n) > uint64(len(data)-12) {
		return nil, nil, errCRXFormat
	}
	header, err := protoFields(data[12 : 12+n])
	if err != nil {
		return nil, nil, err
	}
	archive = data[12+n:]
	var signed []byte
	for _, f := range header {
		if f.num == 10000 {
			signed = f.data
		}
	}
	h := sha256.New()
	h.Write([]byte("CRX3 SignedData\x00"))
	var size [4]byte
	binary.LittleEndian.PutUint32(size[:], uint32(len(signed)))
	h.Write(size[:])
	h.Write(signed)
	h.Write(archive)
	digest := h.Sum(nil)

	for _, f := range header {
		if f.num != 2 && f.num != 3 {
			continue
		}
		proof, err := protoFields(f.data)
		if err != nil {
			return nil, nil, err
		}
		var key, sig []byte
		for _, p := range proof {
			switch p.num {
			case 1:
				key = p.data
			case 2:
				sig = p.data
			}
		}
		if extensionIDFromKey(key) != id {
			continue
		}
		parsed, err := x509.ParsePKIXPublicKey(key)
		if err != nil {
			continue
		}
		switch k := parsed.(type) {
		case *rsa.PublicKey:
			if f.num == 2 && rsa.VerifyPKCS1v15(k, crypto.SHA256, digest, sig) == nil {
				return archive, key, nil
			}
		case *ecdsa.PublicKey:
			if f.num == 3 && ecdsa.VerifyASN1(k, digest, sig) {
				return archive, key, nil
			}
		}
	}
	return nil, nil, errCRXSign
}

func unpackExtension(archive []byte, dir string) error {
	zr, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		return err
	}
	if len(zr.File) > maxUnpackedFiles {
		return errCRXFormat
	}
	remaining := int64(maxUnpackedBytes)
	for _, f := range zr.File {
		name := strings.TrimSuffix(f.Name, "/")
		if name == "_metadata" || strings.HasPrefix(name, "_metadata/") {
			continue
		}
		local := filepath.FromSlash(name)
		if name == "" || strings.ContainsAny(name, "\\:") || !filepath.IsLocal(local) || f.Mode()&os.ModeSymlink != 0 {
			return errCRXFormat
		}
		target := filepath.Join(dir, local)
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		n, err := writeZipFile(f, target, remaining)
		if err != nil {
			return err
		}
		remaining -= n
	}
	return nil
}

func writeZipFile(f *zip.File, target string, limit int64) (int64, error) {
	in, err := f.Open()
	if err != nil {
		return 0, err
	}
	defer in.Close()
	out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return 0, err
	}
	n, err := io.Copy(out, io.LimitReader(in, limit+1))
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil && n > limit {
		err = errCRXFormat
	}
	return n, err
}

func setManifestKey(dir string, pub []byte) error {
	path := filepath.Join(dir, "manifest.json")
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	d := json.NewDecoder(bytes.NewReader(bytes.TrimPrefix(b, []byte("\ufeff"))))
	d.UseNumber()
	var m map[string]any
	if err := d.Decode(&m); err != nil || m == nil {
		return errCRXFormat
	}
	m["key"] = base64.StdEncoding.EncodeToString(pub)
	out, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, out, 0o644)
}
