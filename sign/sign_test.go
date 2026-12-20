// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package sign

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"math/big"
	"testing"
	"time"

	"github.com/carlos7ags/folio/core"
	"github.com/carlos7ags/folio/document"
	"github.com/carlos7ags/folio/reader"
)

// --- Test helpers ---

// generateTestCert creates a self-signed certificate and private key for testing.
func generateTestRSACert(t *testing.T) (*rsa.PrivateKey, *x509.Certificate) {
	t.Helper()

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate RSA key: %v", err)
	}

	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject: pkix.Name{
			CommonName:   "Test Signer",
			Organization: []string{"Folio Test"},
		},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
	}

	certDER, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("create certificate: %v", err)
	}

	cert, err := x509.ParseCertificate(certDER)
	if err != nil {
		t.Fatalf("parse certificate: %v", err)
	}

	return key, cert
}

func generateTestECDSACert(t *testing.T) (*ecdsa.PrivateKey, *x509.Certificate) {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate ECDSA key: %v", err)
	}

	template := &x509.Certificate{
		SerialNumber: big.NewInt(2),
		Subject: pkix.Name{
			CommonName:   "Test ECDSA Signer",
			Organization: []string{"Folio Test"},
		},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
	}

	certDER, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("create certificate: %v", err)
	}

	cert, err := x509.ParseCertificate(certDER)
	if err != nil {
		t.Fatalf("parse certificate: %v", err)
	}

	return key, cert
}

// minimalPDF returns a valid minimal PDF produced by the document package.
func minimalPDF(t *testing.T) []byte {
	t.Helper()
	doc := document.NewDocument(document.PageSizeLetter)
	doc.AddPage()
	var buf bytes.Buffer
	if _, err := doc.WriteTo(&buf); err != nil {
		t.Fatalf("generate minimal PDF: %v", err)
	}
	return buf.Bytes()
}

// --- Algorithm tests ---

func TestAlgorithmHashFunc(t *testing.T) {
	tests := []struct {
		algo Algorithm
		want crypto.Hash
	}{
		{SHA256WithRSA, crypto.SHA256},
		{SHA384WithRSA, crypto.SHA384},
		{SHA512WithRSA, crypto.SHA512},
		{SHA256WithECDSA, crypto.SHA256},
		{SHA384WithECDSA, crypto.SHA384},
		{SHA512WithECDSA, crypto.SHA512},
	}
	for _, tt := range tests {
		if got := tt.algo.HashFunc(); got != tt.want {
			t.Errorf("Algorithm(%d).HashFunc() = %v, want %v", tt.algo, got, tt.want)
		}
	}
}

func TestAlgorithmOIDs(t *testing.T) {
	// Verify SHA256WithRSA returns correct OIDs.
	algo := SHA256WithRSA
	if !algo.DigestOID().Equal(oidSHA256) {
		t.Errorf("DigestOID = %v, want %v", algo.DigestOID(), oidSHA256)
	}
	if !algo.SignatureOID().Equal(oidSHA256WithRSA) {
		t.Errorf("SignatureOID = %v, want %v", algo.SignatureOID(), oidSHA256WithRSA)
	}

	// ECDSA variant.
	algo = SHA256WithECDSA
	if !algo.DigestOID().Equal(oidSHA256) {
		t.Errorf("ECDSA DigestOID = %v, want %v", algo.DigestOID(), oidSHA256)
	}
	if !algo.SignatureOID().Equal(oidECDSAWithSHA256) {
		t.Errorf("ECDSA SignatureOID = %v, want %v", algo.SignatureOID(), oidECDSAWithSHA256)
	}
}

// --- Signer tests ---

func TestNewLocalSignerRSA(t *testing.T) {
	key, cert := generateTestRSACert(t)
	signer, err := NewLocalSigner(key, []*x509.Certificate{cert})
	if err != nil {
		t.Fatalf("NewLocalSigner: %v", err)
	}
	if signer.Algorithm() != SHA256WithRSA {
		t.Errorf("Algorithm = %v, want SHA256WithRSA", signer.Algorithm())
	}
	if len(signer.CertificateChain()) != 1 {
		t.Errorf("CertificateChain length = %d, want 1", len(signer.CertificateChain()))
	}

	// Test signing.
	digest := hashBytes(crypto.SHA256, []byte("test data"))
	sig, err := signer.Sign(digest)
	if err != nil {
		t.Fatalf("Sign: %v", err)
	}
	if len(sig) == 0 {
		t.Error("Sign returned empty signature")
	}
}

func TestNewLocalSignerECDSA(t *testing.T) {
	key, cert := generateTestECDSACert(t)
	signer, err := NewLocalSigner(key, []*x509.Certificate{cert})
	if err != nil {
		t.Fatalf("NewLocalSigner: %v", err)
	}
	if signer.Algorithm() != SHA256WithECDSA {
		t.Errorf("Algorithm = %v, want SHA256WithECDSA", signer.Algorithm())
	}

	digest := hashBytes(crypto.SHA256, []byte("test data"))
	sig, err := signer.Sign(digest)
	if err != nil {
		t.Fatalf("Sign: %v", err)
	}
	if len(sig) == 0 {
		t.Error("Sign returned empty signature")
	}
}

func TestNewLocalSignerNoCerts(t *testing.T) {
	key, _ := generateTestRSACert(t)
	_, err := NewLocalSigner(key, nil)
	if err == nil {
		t.Error("expected error for nil certs")
	}
}

func TestExternalSigner(t *testing.T) {
	_, cert := generateTestRSACert(t)
	signFn := func(digest []byte) ([]byte, error) {
		return []byte("fake-sig"), nil
	}
	signer, err := NewExternalSigner(signFn, []*x509.Certificate{cert}, SHA256WithRSA)
	if err != nil {
		t.Fatalf("NewExternalSigner: %v", err)
	}
	sig, err := signer.Sign([]byte("digest"))
	if err != nil {
		t.Fatalf("Sign: %v", err)
	}
	if string(sig) != "fake-sig" {
		t.Errorf("Sign = %q, want %q", sig, "fake-sig")
	}
}

// --- CMS builder tests ---

func TestBuildCMS_RSA(t *testing.T) {
	key, cert := generateTestRSACert(t)
	signer, err := NewLocalSigner(key, []*x509.Certificate{cert})
	if err != nil {
		t.Fatalf("NewLocalSigner: %v", err)
	}

	digest := hashBytes(crypto.SHA256, []byte("test document content"))
	signingTime := time.Date(2026, 1, 15, 10, 30, 0, 0, time.UTC)

	cms, err := buildCMS(digest, signer, signingTime, nil)
	if err != nil {
		t.Fatalf("buildCMS: %v", err)
	}

	// Verify it's valid ASN.1 by parsing the outer ContentInfo.
	var ci contentInfo
	rest, err := asn1.Unmarshal(cms, &ci)
	if err != nil {
		t.Fatalf("unmarshal ContentInfo: %v", err)
	}
	if len(rest) != 0 {
		t.Errorf("trailing bytes after ContentInfo: %d", len(rest))
	}
	if !ci.ContentType.Equal(oidSignedData) {
		t.Errorf("ContentType = %v, want %v", ci.ContentType, oidSignedData)
	}
}

func TestBuildCMS_ECDSA(t *testing.T) {
	key, cert := generateTestECDSACert(t)
	signer, err := NewLocalSigner(key, []*x509.Certificate{cert})
	if err != nil {
		t.Fatalf("NewLocalSigner: %v", err)
	}

	digest := hashBytes(crypto.SHA256, []byte("test document content"))
	signingTime := time.Now()

	cms, err := buildCMS(digest, signer, signingTime, nil)
	if err != nil {
		t.Fatalf("buildCMS: %v", err)
	}

	var ci contentInfo
	_, err = asn1.Unmarshal(cms, &ci)
	if err != nil {
		t.Fatalf("unmarshal ContentInfo: %v", err)
	}
	if !ci.ContentType.Equal(oidSignedData) {
		t.Errorf("ContentType = %v, want %v", ci.ContentType, oidSignedData)
	}
}

func TestBuildCMS_NoCerts(t *testing.T) {
	_, cert := generateTestRSACert(t)
	signer, _ := NewExternalSigner(
		func(d []byte) ([]byte, error) { return []byte("sig"), nil },
		[]*x509.Certificate{cert},
		SHA256WithRSA,
	)
	// Override to empty chain to test the error path.
	signer.certs = nil

	digest := hashBytes(crypto.SHA256, []byte("test"))
	_, err := buildCMS(digest, signer, time.Now(), nil)
	if err == nil {
		t.Error("expected error for no certificates")
	}
}

// --- Incremental writer tests ---

func TestIncrementalWriter(t *testing.T) {
	pdf := minimalPDF(t)

	prevXref, err := findStartXref(pdf)
	if err != nil {
		t.Fatalf("findStartXref: %v", err)
	}

	// Simulate a trailer.
	trailer := buildFakeTrailer()

	iw := newIncrementalWriter(pdf, prevXref, trailer)

	// Add a new object.
	testDict := newTestDict()
	iw.addObject(5, testDict)

	result, err := iw.write()
	if err != nil {
		t.Fatalf("write: %v", err)
	}

	// The result should start with the original PDF.
	if !bytes.HasPrefix(result, pdf) {
		t.Error("result does not start with original PDF")
	}

	// Should contain the new object.
	if !bytes.Contains(result, []byte("5 0 obj")) {
		t.Error("result does not contain new object")
	}

	// Should have xref, trailer, startxref.
	if !bytes.Contains(result, []byte("xref")) {
		t.Error("result does not contain xref")
	}
	if !bytes.Contains(result, []byte("trailer")) {
		t.Error("result does not contain trailer")
	}
	if !bytes.Contains(result, []byte("/Prev")) {
		t.Error("result does not contain /Prev in trailer")
	}
	if !bytes.Contains(result, []byte("startxref")) {
		t.Error("result does not contain startxref")
	}
}

func TestFindStartXref(t *testing.T) {
	pdf := minimalPDF(t)
	offset, err := findStartXref(pdf)
	if err != nil {
		t.Fatalf("findStartXref: %v", err)
	}
	if offset <= 0 {
		t.Errorf("startxref offset = %d, want > 0", offset)
	}
}

// --- Placeholder tests ---

func TestSigDictWriteTo(t *testing.T) {
	sd := buildSigDict("Test User", "Test City", "Testing", "test@example.com")

	var buf bytes.Buffer
	_, err := sd.WriteTo(&buf)
	if err != nil {
		t.Fatalf("WriteTo: %v", err)
	}

	output := buf.String()

	// Check required fields.
	checks := []string{
		"/Type /Sig",
		"/Filter /Adobe.PPKLite",
		"/SubFilter /ETSI.CAdES.detached",
		"/Name (Test User)",
		"/Location (Test City)",
		"/Reason (Testing)",
		"/ContactInfo (test@example.com)",
		"/ByteRange",
		"/Contents <",
	}
	for _, check := range checks {
		if !bytes.Contains([]byte(output), []byte(check)) {
			t.Errorf("output missing %q", check)
		}
	}
}

func TestPatchByteRange(t *testing.T) {
	sd := buildSigDict("", "", "", "")
	var buf bytes.Buffer
	buf.WriteString("5 0 obj\n")
	_, _ = sd.WriteTo(&buf)
	buf.WriteString("\nendobj\n")

	pdf := buf.Bytes()

	ph, err := locatePlaceholders(pdf, 5)
	if err != nil {
		t.Fatalf("locatePlaceholders: %v", err)
	}

	patchByteRange(pdf, ph)

	// After patching, /ByteRange should contain real values.
	brArea := string(pdf[ph.ByteRangeOffset : ph.ByteRangeOffset+len(byteRangePlaceholder)])
	if brArea[0] != '[' {
		t.Errorf("patched ByteRange does not start with [: %q", brArea)
	}
	// The first value should be 0000000000 (offset 0).
	if !bytes.Contains([]byte(brArea), []byte("0000000000")) {
		t.Errorf("patched ByteRange missing offset 0: %q", brArea)
	}
}

func TestPatchContents(t *testing.T) {
	sd := buildSigDict("", "", "", "")
	var buf bytes.Buffer
	buf.WriteString("5 0 obj\n")
	_, _ = sd.WriteTo(&buf)
	buf.WriteString("\nendobj\n")

	pdf := buf.Bytes()

	ph, err := locatePlaceholders(pdf, 5)
	if err != nil {
		t.Fatalf("locatePlaceholders: %v", err)
	}

	sig := []byte{0xDE, 0xAD, 0xBE, 0xEF}
	if err := patchContents(pdf, ph, sig); err != nil {
		t.Fatalf("patchContents: %v", err)
	}

	// The hex string should start with DEADBEEF followed by zeros.
	contentsArea := string(pdf[ph.ContentsOffset+1 : ph.ContentsOffset+9])
	if contentsArea != "DEADBEEF" {
		t.Errorf("patched Contents = %q, want DEADBEEF...", contentsArea)
	}
}

func TestPatchContentsTooLarge(t *testing.T) {
	sd := buildSigDict("", "", "", "")
	var buf bytes.Buffer
	buf.WriteString("5 0 obj\n")
	_, _ = sd.WriteTo(&buf)
	buf.WriteString("\nendobj\n")

	pdf := buf.Bytes()

	ph, err := locatePlaceholders(pdf, 5)
	if err != nil {
		t.Fatalf("locatePlaceholders: %v", err)
	}

	// Create a signature that's too large.
	sig := make([]byte, contentsPlaceholderLen/2+1)
	if err := patchContents(pdf, ph, sig); err == nil {
		t.Error("expected error for oversized signature")
	}
}

// --- SignPDF integration test ---

func TestSignPDF_BB(t *testing.T) {
	key, cert := generateTestRSACert(t)
	signer, err := NewLocalSigner(key, []*x509.Certificate{cert})
	if err != nil {
		t.Fatalf("NewLocalSigner: %v", err)
	}

	pdf := minimalPDF(t)

	signed, err := SignPDF(pdf, Options{
		Signer:      signer,
		Level:       LevelBB,
		Name:        "Test Signer",
		Reason:      "Testing",
		Location:    "Test Lab",
		SigningTime: time.Date(2026, 3, 15, 12, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("SignPDF: %v", err)
	}

	// Signed PDF should be larger than original.
	if len(signed) <= len(pdf) {
		t.Errorf("signed PDF (%d bytes) not larger than original (%d bytes)", len(signed), len(pdf))
	}

	// Should start with original PDF.
	if !bytes.HasPrefix(signed, pdf) {
		t.Error("signed PDF does not start with original")
	}

	// Should contain signature dictionary markers.
	if !bytes.Contains(signed, []byte("/Type /Sig")) {
		t.Error("signed PDF missing /Type /Sig")
	}
	if !bytes.Contains(signed, []byte("/SubFilter /ETSI.CAdES.detached")) {
		t.Error("signed PDF missing PAdES SubFilter")
	}
	if !bytes.Contains(signed, []byte("/ByteRange")) {
		t.Error("signed PDF missing /ByteRange")
	}

	// /Contents should not be all zeros (signature was patched).
	contentsIdx := bytes.Index(signed, []byte("/Contents <"))
	if contentsIdx < 0 {
		t.Fatal("signed PDF missing /Contents")
	}
	hexStart := contentsIdx + len("/Contents <")
	// Check first few hex chars are not all zeros.
	hexArea := signed[hexStart : hexStart+16]
	allZero := true
	for _, b := range hexArea {
		if b != '0' {
			allZero = false
			break
		}
	}
	if allZero {
		t.Error("/Contents appears to be all zeros — signature not patched")
	}
}

func TestSignPDF_ECDSA(t *testing.T) {
	key, cert := generateTestECDSACert(t)
	signer, err := NewLocalSigner(key, []*x509.Certificate{cert})
	if err != nil {
		t.Fatalf("NewLocalSigner: %v", err)
	}

	signed, err := SignPDF(minimalPDF(t), Options{
		Signer: signer,
		Level:  LevelBB,
	})
	if err != nil {
		t.Fatalf("SignPDF: %v", err)
	}
	if !bytes.Contains(signed, []byte("/Type /Sig")) {
		t.Error("signed PDF missing /Type /Sig")
	}
}

func TestSignPDF_NilSigner(t *testing.T) {
	_, err := SignPDF(minimalPDF(t), Options{})
	if err == nil {
		t.Error("expected error for nil signer")
	}
}

func TestSignPDF_BTWithoutTSA(t *testing.T) {
	key, cert := generateTestRSACert(t)
	signer, _ := NewLocalSigner(key, []*x509.Certificate{cert})

	_, err := SignPDF(minimalPDF(t), Options{
		Signer: signer,
		Level:  LevelBT,
	})
	if err == nil {
		t.Error("expected error for B-T without TSA")
	}
}

// --- Signature widget placement tests ---

func TestSignPDF_WidgetOnFirstPage(t *testing.T) {
	tests := []struct {
		name string
		pdf  func(t *testing.T) []byte
	}{
		{"no prior annots", func(t *testing.T) []byte { return pdfWithPages(t, 2) }},
		{"direct annots array", pdfWithLink},
		{"indirect annots array", func(t *testing.T) []byte { return withIndirectAnnots(t, pdfWithLink(t)) }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			pdf := tc.pdf(t)
			before := firstPageAnnots(t, pdf)

			signed := signTestPDF(t, pdf)

			annots := assertSigWidgetsOnFirstPage(t, signed, 1)
			if len(annots) != len(before)+1 {
				t.Fatalf("first page /Annots has %d entries, want %d", len(annots), len(before)+1)
			}
			for i, ref := range before {
				if !sameRef(annots[i], ref) {
					t.Errorf("/Annots[%d] = %v, want existing annotation %v", i, annots[i], ref)
				}
			}

			// The signature covers the page update and the whole file
			// apart from /Contents.
			rep, err := Verify(signed, VerifyOptions{})
			if err != nil {
				t.Fatalf("Verify: %v", err)
			}
			if len(rep.Signatures) != 1 {
				t.Fatalf("len(rep.Signatures) = %d, want 1", len(rep.Signatures))
			}
			got := rep.Signatures[0]
			if !got.DigestValid || !got.SignatureValid || !got.ByteRangeCoversFile {
				t.Errorf("DigestValid/SignatureValid/ByteRangeCoversFile = %v/%v/%v, want all true",
					got.DigestValid, got.SignatureValid, got.ByteRangeCoversFile)
			}
		})
	}
}

func TestSignPDF_WidgetOnlyOnFirstPage(t *testing.T) {
	signed := signTestPDF(t, pdfWithPages(t, 2))

	r, err := reader.Parse(signed)
	if err != nil {
		t.Fatalf("reader.Parse: %v", err)
	}
	second, err := r.Page(1)
	if err != nil {
		t.Fatalf("Page(1): %v", err)
	}
	if annots := second.Dict().Get("Annots"); annots != nil {
		t.Errorf("second page /Annots = %v, want none", annots)
	}
}

func TestSignPDF_IndirectAnnotsArrayUnchanged(t *testing.T) {
	pdf := withIndirectAnnots(t, pdfWithLink(t))
	r, err := reader.Parse(pdf)
	if err != nil {
		t.Fatalf("reader.Parse: %v", err)
	}
	pageRef, _ := testFirstPage(t, r)
	pageObj, err := r.ResolveObject(pageRef)
	if err != nil {
		t.Fatalf("resolve first page: %v", err)
	}
	arrRef, ok := pageObj.(*core.PdfDictionary).Get("Annots").(*core.PdfIndirectReference)
	if !ok {
		t.Fatal("fixture /Annots is not an indirect reference")
	}

	signed := signTestPDF(t, pdf)

	// The page now holds a direct array; the old array object keeps
	// only the link, so no other page that shares it gains the widget.
	sr, err := reader.Parse(signed)
	if err != nil {
		t.Fatalf("reader.Parse(signed): %v", err)
	}
	_, pageDict := testFirstPage(t, sr)
	if _, ok := pageDict.Get("Annots").(*core.PdfArray); !ok {
		t.Errorf("signed first page /Annots = %T, want a direct array", pageDict.Get("Annots"))
	}
	arrObj, err := sr.ResolveObject(arrRef)
	if err != nil {
		t.Fatalf("resolve old /Annots array: %v", err)
	}
	if arr, ok := arrObj.(*core.PdfArray); !ok || arr.Len() != 1 {
		t.Errorf("old /Annots array object = %v, want the one link annotation", arrObj)
	}
}

func TestSignPDF_SecondSignatureKeepsFirstWidget(t *testing.T) {
	first := signTestPDF(t, minimalPDF(t))
	firstAnnots := firstPageAnnots(t, first)

	second := signTestPDF(t, first)

	annots := assertSigWidgetsOnFirstPage(t, second, 2)
	if len(annots) != 2 {
		t.Fatalf("first page /Annots has %d entries, want 2", len(annots))
	}
	if !sameRef(annots[0], firstAnnots[0]) {
		t.Errorf("/Annots[0] = %v, want the first signature widget %v", annots[0], firstAnnots[0])
	}

	rep, err := Verify(second, VerifyOptions{})
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if len(rep.Signatures) != 2 {
		t.Fatalf("len(rep.Signatures) = %d, want 2", len(rep.Signatures))
	}
	covering := 0
	for i, s := range rep.Signatures {
		if !s.DigestValid || !s.SignatureValid {
			t.Errorf("signature %d DigestValid/SignatureValid = %v/%v, want true/true",
				i, s.DigestValid, s.SignatureValid)
		}
		if s.ByteRangeCoversFile {
			covering++
		}
	}
	// Only the second signature reaches the end of the file; the first
	// still covers its own revision.
	if covering != 1 {
		t.Errorf("%d signatures cover the whole file, want 1", covering)
	}
}

func TestBuildPageWithWidget_AnnotsEntry(t *testing.T) {
	r, err := reader.Parse(minimalPDF(t))
	if err != nil {
		t.Fatalf("reader.Parse: %v", err)
	}
	const widgetObjNum = 99

	tests := []struct {
		name    string
		annots  core.PdfObject
		wantLen int
		wantErr bool
	}{
		{"null", core.NewPdfNull(), 1, false},
		{"not an array", core.NewPdfName("Bogus"), 0, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			page := core.NewPdfDictionary()
			page.Set("Type", core.NewPdfName("Page"))
			page.Set("Annots", tc.annots)

			got, err := buildPageWithWidget(r, page, widgetObjNum)
			if tc.wantErr {
				if err == nil {
					t.Error("expected error")
				}
				return
			}
			if err != nil {
				t.Fatalf("buildPageWithWidget: %v", err)
			}
			annots, ok := got.Get("Annots").(*core.PdfArray)
			if !ok || annots.Len() != tc.wantLen {
				t.Fatalf("/Annots = %v, want %d entries", got.Get("Annots"), tc.wantLen)
			}
			if !sameRef(annots.At(annots.Len()-1), core.NewPdfIndirectReference(widgetObjNum, 0)) {
				t.Errorf("last /Annots entry = %v, want %d 0 R", annots.At(annots.Len()-1), widgetObjNum)
			}
		})
	}
}

// --- TLV / ASN.1 helper tests ---

func TestMarshalTLV(t *testing.T) {
	// Short form: content < 128 bytes.
	content := []byte{0x01, 0x02, 0x03}
	tlv := marshalTLV(0x30, content)
	if tlv[0] != 0x30 {
		t.Errorf("tag = 0x%02X, want 0x30", tlv[0])
	}
	if tlv[1] != 3 {
		t.Errorf("length = %d, want 3", tlv[1])
	}
	if !bytes.Equal(tlv[2:], content) {
		t.Errorf("content mismatch")
	}

	// Long form: content >= 128 bytes.
	bigContent := make([]byte, 200)
	tlv = marshalTLV(0x31, bigContent)
	if tlv[0] != 0x31 {
		t.Errorf("tag = 0x%02X, want 0x31", tlv[0])
	}
	if tlv[1]&0x80 == 0 {
		t.Error("expected long form length encoding")
	}
}

func TestStripTag(t *testing.T) {
	// Short form.
	data := []byte{0x31, 0x03, 0xAA, 0xBB, 0xCC}
	inner := stripTag(data)
	if !bytes.Equal(inner, []byte{0xAA, 0xBB, 0xCC}) {
		t.Errorf("stripTag short = %X, want AABBCC", inner)
	}

	// Long form.
	data = []byte{0x31, 0x81, 0x80}
	data = append(data, make([]byte, 128)...)
	inner = stripTag(data)
	if len(inner) != 128 {
		t.Errorf("stripTag long len = %d, want 128", len(inner))
	}
}

// --- DSS tests ---

func TestDSSBuild(t *testing.T) {
	dss := NewDSS()

	// Add some fake data.
	cert1 := []byte("cert-1-der")
	cert2 := []byte("cert-2-der")
	ocsp1 := []byte("ocsp-1-der")
	sigContents := []byte("fake-signature-contents")

	dss.AddSignatureValidation(sigContents, []*x509.Certificate{
		{Raw: cert1}, {Raw: cert2},
	}, [][]byte{ocsp1}, nil)

	if len(dss.Certs) != 2 {
		t.Errorf("Certs count = %d, want 2", len(dss.Certs))
	}
	if len(dss.OCSPs) != 1 {
		t.Errorf("OCSPs count = %d, want 1", len(dss.OCSPs))
	}
	if len(dss.VRI) != 1 {
		t.Errorf("VRI count = %d, want 1", len(dss.VRI))
	}

	// Build the DSS dictionary.
	var objects []core.PdfObject
	addObject := func(obj core.PdfObject) *core.PdfIndirectReference {
		num := len(objects) + 100
		objects = append(objects, obj)
		return core.NewPdfIndirectReference(num, 0)
	}

	dssDict := dss.Build(addObject)
	if dssDict.Get("Certs") == nil {
		t.Error("DSS missing /Certs")
	}
	if dssDict.Get("OCSPs") == nil {
		t.Error("DSS missing /OCSPs")
	}
	if dssDict.Get("VRI") == nil {
		t.Error("DSS missing /VRI")
	}
}

func TestDSSDeduplicate(t *testing.T) {
	dss := NewDSS()

	cert := []byte("same-cert-der")
	sig1 := []byte("sig-1")
	sig2 := []byte("sig-2")

	dss.AddSignatureValidation(sig1, []*x509.Certificate{{Raw: cert}}, nil, nil)
	dss.AddSignatureValidation(sig2, []*x509.Certificate{{Raw: cert}}, nil, nil)

	// The same cert should appear only once in the global list.
	if len(dss.Certs) != 1 {
		t.Errorf("Certs count = %d, want 1 (dedup)", len(dss.Certs))
	}
	// But two VRI entries.
	if len(dss.VRI) != 2 {
		t.Errorf("VRI count = %d, want 2", len(dss.VRI))
	}
}

func TestComputeVRIKey(t *testing.T) {
	key := computeVRIKey([]byte("test"))
	// SHA-1 of "test" = A94A8FE5CCB19BA61C4C0873D391E987982FBBD3
	if len(key) != 40 {
		t.Errorf("VRI key length = %d, want 40", len(key))
	}
	// Must be uppercase hex.
	for _, c := range key {
		if (c < '0' || c > '9') && (c < 'A' || c > 'F') {
			t.Errorf("VRI key has non-uppercase-hex char: %c", c)
			break
		}
	}
}

func TestAddDSS(t *testing.T) {
	pdf := minimalPDF(t)

	dss := NewDSS()
	dss.addCert([]byte("test-cert"))

	result, err := AddDSS(pdf, dss)
	if err != nil {
		t.Fatalf("AddDSS: %v", err)
	}

	if len(result) <= len(pdf) {
		t.Error("result should be larger than input")
	}
	if !bytes.Contains(result, []byte("/DSS")) {
		t.Error("result missing /DSS in catalog")
	}
}

// --- OCSP tests ---

func TestBuildOCSPRequest(t *testing.T) {
	_, cert := generateTestRSACert(t)
	_, issuer := generateTestRSACert(t)

	reqDER, err := buildOCSPRequest(cert, issuer)
	if err != nil {
		t.Fatalf("buildOCSPRequest: %v", err)
	}
	if len(reqDER) == 0 {
		t.Error("OCSP request is empty")
	}

	// Should be valid ASN.1.
	var req ocspRequest
	_, err = asn1.Unmarshal(reqDER, &req)
	if err != nil {
		t.Fatalf("unmarshal OCSP request: %v", err)
	}
	if len(req.TBSRequest.RequestList) != 1 {
		t.Errorf("RequestList length = %d, want 1", len(req.TBSRequest.RequestList))
	}
}

func TestValidateOCSPResponse(t *testing.T) {
	// Build a minimal valid OCSP response (status=successful).
	resp := ocspResponse{ResponseStatus: 0}
	der, _ := asn1.Marshal(resp)
	if err := validateOCSPResponse(der); err != nil {
		t.Errorf("validate successful response: %v", err)
	}

	// Build a failed response.
	resp.ResponseStatus = 2 // malformedRequest
	der, _ = asn1.Marshal(resp)
	if err := validateOCSPResponse(der); err == nil {
		t.Error("expected error for failed OCSP response")
	}
}

// --- Document timestamp tests ---

func TestDocTimestampDictWriteTo(t *testing.T) {
	d := &docTimestampDict{}
	var buf bytes.Buffer
	_, err := d.WriteTo(&buf)
	if err != nil {
		t.Fatalf("WriteTo: %v", err)
	}

	output := buf.String()
	checks := []string{
		"/Type /DocTimeStamp",
		"/Filter /Adobe.PPKLite",
		"/SubFilter /ETSI.RFC3161",
		"/ByteRange",
		"/Contents <",
	}
	for _, check := range checks {
		if !bytes.Contains([]byte(output), []byte(check)) {
			t.Errorf("output missing %q", check)
		}
	}
}

// --- TSA tests ---

func TestBuildTimestampReq(t *testing.T) {
	digest := hashBytes(crypto.SHA256, []byte("test data"))
	reqDER, err := buildTimestampReq(digest, crypto.SHA256)
	if err != nil {
		t.Fatalf("buildTimestampReq: %v", err)
	}
	if len(reqDER) == 0 {
		t.Error("timestamp request is empty")
	}

	// Parse back.
	var req timeStampReq
	_, err = asn1.Unmarshal(reqDER, &req)
	if err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if req.Version != 1 {
		t.Errorf("version = %d, want 1", req.Version)
	}
	if !req.CertReq {
		t.Error("CertReq should be true")
	}
}

func TestBuildTimestampReqUnsupported(t *testing.T) {
	_, err := buildTimestampReq([]byte("x"), crypto.SHA1)
	if err == nil {
		t.Error("expected error for unsupported hash")
	}
}

// --- SignPDF B-LT integration test ---

func TestSignPDF_BLT(t *testing.T) {
	key, cert := generateTestRSACert(t)
	signer, _ := NewLocalSigner(key, []*x509.Certificate{cert})

	// B-LT requires TSA — we can't hit a real TSA in unit tests,
	// so we test the validation path separately.
	// Instead, test that B-LT without TSA returns an error.
	_, err := SignPDF(minimalPDF(t), Options{
		Signer: signer,
		Level:  LevelBLT,
	})
	if err == nil {
		t.Error("expected error for B-LT without TSA")
	}
}

// --- Helpers ---

// pdfWithPages returns a document with n blank pages and no annotations.
func pdfWithPages(t *testing.T, n int) []byte {
	t.Helper()
	doc := document.NewDocument(document.PageSizeLetter)
	for range n {
		doc.AddPage()
	}
	var buf bytes.Buffer
	if _, err := doc.WriteTo(&buf); err != nil {
		t.Fatalf("generate PDF: %v", err)
	}
	return buf.Bytes()
}

// pdfWithLink returns a one-page document whose page has a link annotation
// in a direct /Annots array.
func pdfWithLink(t *testing.T) []byte {
	t.Helper()
	doc := document.NewDocument(document.PageSizeLetter)
	page := doc.AddPage()
	page.AddLink([4]float64{72, 72, 144, 96}, "https://example.com")
	var buf bytes.Buffer
	if _, err := doc.WriteTo(&buf); err != nil {
		t.Fatalf("generate PDF: %v", err)
	}
	if _, ok := testFirstPageDict(t, buf.Bytes()).Get("Annots").(*core.PdfArray); !ok {
		t.Fatal("fixture first page has no direct /Annots array")
	}
	return buf.Bytes()
}

// withIndirectAnnots moves the first page's direct /Annots array into its
// own object through an incremental update, so /Annots becomes an indirect
// reference.
func withIndirectAnnots(t *testing.T, pdf []byte) []byte {
	t.Helper()
	r, err := reader.Parse(pdf)
	if err != nil {
		t.Fatalf("reader.Parse: %v", err)
	}
	prevXref, err := findStartXref(pdf)
	if err != nil {
		t.Fatalf("findStartXref: %v", err)
	}
	pageRef, pageDict := testFirstPage(t, r)
	annots, ok := pageDict.Get("Annots").(*core.PdfArray)
	if !ok {
		t.Fatal("first page has no direct /Annots array")
	}

	arrObjNum := r.MaxObjectNumber() + 1
	page := core.NewPdfDictionary()
	for key, value := range pageDict.All() {
		page.Set(key, value)
	}
	page.Set("Annots", core.NewPdfIndirectReference(arrObjNum, 0))

	iw := newIncrementalWriter(pdf, prevXref, r.Trailer())
	iw.addObject(arrObjNum, core.NewPdfArray(arrayElements(annots)...))
	iw.addObject(pageRef.Num(), page)
	out, err := iw.write()
	if err != nil {
		t.Fatalf("incrementalWriter.write: %v", err)
	}
	return out
}

// signTestPDF signs pdf at B-B with a fresh RSA key.
func signTestPDF(t *testing.T, pdf []byte) []byte {
	t.Helper()
	key, cert := generateTestRSACert(t)
	signer, err := NewLocalSigner(key, []*x509.Certificate{cert})
	if err != nil {
		t.Fatalf("NewLocalSigner: %v", err)
	}
	signed, err := SignPDF(pdf, Options{Signer: signer, Level: LevelBB, SigningTime: time.Now()})
	if err != nil {
		t.Fatalf("SignPDF: %v", err)
	}
	return signed
}

// testFirstPage returns the first page's reference and dictionary, read
// straight from the catalog's /Pages /Kids rather than through firstPage.
// The document package writes a flat page tree.
func testFirstPage(t *testing.T, r *reader.PdfReader) (*core.PdfIndirectReference, *core.PdfDictionary) {
	t.Helper()
	pagesObj, err := r.ResolveObject(r.Catalog().Get("Pages"))
	if err != nil {
		t.Fatalf("resolve /Pages: %v", err)
	}
	pages, ok := pagesObj.(*core.PdfDictionary)
	if !ok {
		t.Fatal("/Pages is not a dictionary")
	}
	kids, ok := pages.Get("Kids").(*core.PdfArray)
	if !ok || kids.Len() == 0 {
		t.Fatal("/Pages has no /Kids")
	}
	ref, ok := kids.At(0).(*core.PdfIndirectReference)
	if !ok {
		t.Fatal("/Kids[0] is not an indirect reference")
	}
	pageObj, err := r.ResolveObject(ref)
	if err != nil {
		t.Fatalf("resolve first page: %v", err)
	}
	pageDict, ok := pageObj.(*core.PdfDictionary)
	if !ok {
		t.Fatal("first page is not a dictionary")
	}
	return ref, pageDict
}

// testFirstPageDict parses pdf and returns its first page dictionary.
func testFirstPageDict(t *testing.T, pdf []byte) *core.PdfDictionary {
	t.Helper()
	r, err := reader.Parse(pdf)
	if err != nil {
		t.Fatalf("reader.Parse: %v", err)
	}
	_, d := testFirstPage(t, r)
	return d
}

// firstPageAnnots returns the entries of the first page's /Annots,
// resolving an indirect array, or nil when the page has none.
func firstPageAnnots(t *testing.T, pdf []byte) []core.PdfObject {
	t.Helper()
	r, err := reader.Parse(pdf)
	if err != nil {
		t.Fatalf("reader.Parse: %v", err)
	}
	_, pageDict := testFirstPage(t, r)
	entry := pageDict.Get("Annots")
	if entry == nil {
		return nil
	}
	obj, err := r.ResolveObject(entry)
	if err != nil {
		t.Fatalf("resolve /Annots: %v", err)
	}
	arr, ok := obj.(*core.PdfArray)
	if !ok {
		t.Fatalf("/Annots = %T, want an array", obj)
	}
	return arrayElements(arr)
}

// assertSigWidgetsOnFirstPage checks that the AcroForm holds wantWidgets
// signature fields, that each is listed in the first page's /Annots, and
// that each one's /P points to that page. It returns the page's /Annots.
func assertSigWidgetsOnFirstPage(t *testing.T, pdf []byte, wantWidgets int) []core.PdfObject {
	t.Helper()
	r, err := reader.Parse(pdf)
	if err != nil {
		t.Fatalf("reader.Parse: %v", err)
	}
	pageRef, _ := testFirstPage(t, r)
	annots := firstPageAnnots(t, pdf)

	afObj, err := r.ResolveObject(r.Catalog().Get("AcroForm"))
	if err != nil {
		t.Fatalf("resolve /AcroForm: %v", err)
	}
	af, ok := afObj.(*core.PdfDictionary)
	if !ok {
		t.Fatal("/AcroForm is not a dictionary")
	}
	fields, ok := af.Get("Fields").(*core.PdfArray)
	if !ok {
		t.Fatal("/AcroForm /Fields is not an array")
	}

	widgets := 0
	for _, fieldRef := range fields.All() {
		fieldObj, err := r.ResolveObject(fieldRef)
		if err != nil {
			t.Fatalf("resolve field %v: %v", fieldRef, err)
		}
		field, ok := fieldObj.(*core.PdfDictionary)
		if !ok {
			continue
		}
		if ft, ok := field.Get("FT").(*core.PdfName); !ok || ft.Value != "Sig" {
			continue
		}
		widgets++
		if !sameRef(field.Get("P"), pageRef) {
			t.Errorf("widget %v /P = %v, want first page %v", fieldRef, field.Get("P"), pageRef)
		}
		listed := false
		for _, a := range annots {
			if sameRef(a, fieldRef) {
				listed = true
			}
		}
		if !listed {
			t.Errorf("widget %v is not in the first page's /Annots %v", fieldRef, annots)
		}
	}
	if widgets != wantWidgets {
		t.Errorf("found %d signature widgets, want %d", widgets, wantWidgets)
	}
	return annots
}

// arrayElements returns the elements of arr in order.
func arrayElements(arr *core.PdfArray) []core.PdfObject {
	out := make([]core.PdfObject, 0, arr.Len())
	for _, e := range arr.All() {
		out = append(out, e)
	}
	return out
}

// sameRef reports whether a and b are indirect references to the same object.
func sameRef(a, b core.PdfObject) bool {
	ra, ok := a.(*core.PdfIndirectReference)
	if !ok {
		return false
	}
	rb, ok := b.(*core.PdfIndirectReference)
	return ok && ra.Num() == rb.Num() && ra.Gen() == rb.Gen()
}

func buildFakeTrailer() *core.PdfDictionary {
	d := core.NewPdfDictionary()
	d.Set("Size", core.NewPdfInteger(5))
	d.Set("Root", core.NewPdfIndirectReference(1, 0))
	return d
}

func newTestDict() *core.PdfDictionary {
	d := core.NewPdfDictionary()
	d.Set("Type", core.NewPdfName("Test"))
	return d
}

// TestSignPDF_IndirectFieldsArrayKept is the reproduction of issue #537:
// signing a PDF whose AcroForm /Fields is an indirect object keeps the
// fields that were already there.
func TestSignPDF_IndirectFieldsArrayKept(t *testing.T) {
	pdf := minimalPDF(t)
	r, err := reader.Parse(pdf)
	if err != nil {
		t.Fatalf("reader.Parse: %v", err)
	}
	prevXref, err := findStartXref(pdf)
	if err != nil {
		t.Fatalf("findStartXref: %v", err)
	}
	catalogNum, err := getCatalogObjNum(r.Trailer())
	if err != nil {
		t.Fatal(err)
	}
	fieldNum := r.MaxObjectNumber() + 1
	fieldsNum, formNum := fieldNum+1, fieldNum+2

	field := core.NewPdfDictionary()
	field.Set("FT", core.NewPdfName("Tx"))
	field.Set("T", core.NewPdfLiteralString("OldField"))
	form := core.NewPdfDictionary()
	form.Set("Fields", core.NewPdfIndirectReference(fieldsNum, 0))
	catalog := core.NewPdfDictionary()
	for key, value := range r.Catalog().All() {
		catalog.Set(key, value)
	}
	catalog.Set("AcroForm", core.NewPdfIndirectReference(formNum, 0))

	iw := newIncrementalWriter(pdf, prevXref, r.Trailer())
	iw.addObject(fieldNum, field)
	iw.addObject(fieldsNum, core.NewPdfArray(core.NewPdfIndirectReference(fieldNum, 0)))
	iw.addObject(formNum, form)
	iw.addObject(catalogNum, catalog)
	withForm, err := iw.write()
	if err != nil {
		t.Fatalf("incrementalWriter.write: %v", err)
	}

	sr, err := reader.Parse(signTestPDF(t, withForm))
	if err != nil {
		t.Fatalf("reader.Parse(signed): %v", err)
	}
	formObj, err := sr.ResolveObject(sr.Catalog().Get("AcroForm"))
	if err != nil {
		t.Fatalf("resolve /AcroForm: %v", err)
	}
	fieldsObj, err := sr.ResolveObject(formObj.(*core.PdfDictionary).Get("Fields"))
	if err != nil {
		t.Fatalf("resolve /Fields: %v", err)
	}
	fields, ok := fieldsObj.(*core.PdfArray)
	if !ok {
		t.Fatalf("/Fields = %T, want an array", fieldsObj)
	}
	kept := false
	for _, f := range fields.All() {
		if ref, ok := f.(*core.PdfIndirectReference); ok && ref.Num() == fieldNum {
			kept = true
		}
	}
	if fields.Len() != 2 || !kept {
		t.Errorf("signed /Fields has %d entries, old field kept = %v; want the signature and the old field", fields.Len(), kept)
	}
}
