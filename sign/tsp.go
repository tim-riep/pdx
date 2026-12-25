package sign

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/x509"
	"encoding/asn1"
	"io"
	"math/big"
	"net/http"
	"time"

	"github.com/tim-riep/pdx/msg"
)

// OIDTSTInfo is the content type of a timestamp (RFC 3161 2.4.2).
var OIDTSTInfo = oidTSTInfo

// TSA requests timestamps according to RFC 3161 from a service over HTTP
// (RFC 3161 3.4, media type application/timestamp-query).
type TSA struct {
	URL string
	// Client is the HTTP client, default with a 30 second timeout.
	Client *http.Client
	// Hash is the algorithm for the imprint, default SHA-256.
	Hash crypto.Hash
}

// maxTSAResponse limits the response of a timestamp service.
const maxTSAResponse = 1 << 20

// Timestamp returns a timestamp over data as a CMS ContentInfo. It
// checks that the imprint and nonce of the response match the request.
func (t *TSA) Timestamp(ctx context.Context, data []byte) ([]byte, error) {
	hash := t.Hash
	if hash == 0 {
		hash = crypto.SHA256
	}
	h := hash.New()
	h.Write(data)
	imprint := h.Sum(nil)
	nonce, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 63))
	if err != nil {
		return nil, err
	}
	req := seq(
		integer(big.NewInt(1)),
		seq(algorithm(hashOIDs[hash], false), octets(imprint)),
		integer(nonce),
		[]byte{0x01, 0x01, 0xff}, // certReq TRUE: include the certificate of the service
	)
	client := t.Client
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	hr, err := http.NewRequestWithContext(ctx, http.MethodPost, t.URL, bytes.NewReader(req))
	if err != nil {
		return nil, err
	}
	hr.Header.Set("Content-Type", "application/timestamp-query")
	resp, err := client.Do(hr)
	if err != nil {
		return nil, msg.Errorf("PDX-SIGN-121", "time stamp service: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxTSAResponse))
	if err != nil {
		return nil, msg.Errorf("PDX-SIGN-121", "time stamp service: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, msg.Errorf("PDX-SIGN-136", "the time stamp service answers with %s", resp.Status)
	}
	token, err := parseTimeStampResp(body)
	if err != nil {
		return nil, err
	}
	info, err := ParseTimeStamp(token)
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(info.Imprint, imprint) {
		return nil, msg.New("PDX-SIGN-137", "time stamp: the imprint does not match the request")
	}
	if info.Nonce == nil || info.Nonce.Cmp(nonce) != 0 {
		return nil, msg.New("PDX-SIGN-138", "time stamp: the nonce does not match the request")
	}
	return token, nil
}

type pkiStatusInfo struct {
	Status       int
	StatusString asn1.RawValue  `asn1:"optional"`
	FailInfo     asn1.BitString `asn1:"optional"`
}

type timeStampResp struct {
	Status pkiStatusInfo
	Token  asn1.RawValue `asn1:"optional"`
}

// parseTimeStampResp returns the token of a successful response.
func parseTimeStampResp(der []byte) ([]byte, error) {
	var r timeStampResp
	rest, err := asn1.Unmarshal(der, &r)
	if err != nil || len(rest) > 0 {
		return nil, msg.Errorf("PDX-SIGN-139", "time stamp: answer not readable")
	}
	// granted (0) or grantedWithMods (1), RFC 3161 2.4.2.
	if r.Status.Status > 1 {
		return nil, msg.Errorf("PDX-SIGN-140", "time stamp rejected, status %d", r.Status.Status)
	}
	if len(r.Token.FullBytes) == 0 {
		return nil, msg.New("PDX-SIGN-141", "time stamp: answer without a token")
	}
	return r.Token.FullBytes, nil
}

// TimeStampInfo are the attributes of a timestamp.
type TimeStampInfo struct {
	Time    time.Time
	Imprint []byte
	Hash    asn1.ObjectIdentifier
	Nonce   *big.Int
	Serial  *big.Int
	// Certificates are the certificates in the token, that of the service first,
	// if included.
	Certificates []*x509.Certificate
}

type messageImprint struct {
	Alg  algorithmIdentifier
	Hash []byte
}

type algorithmIdentifier struct {
	Algorithm  asn1.ObjectIdentifier
	Parameters asn1.RawValue `asn1:"optional"`
}

// accuracy is a SEQUENCE (RFC 3161 2.4.2). As a RawValue it would take up the
// following nonce if it were absent.
type accuracy struct {
	Seconds int `asn1:"optional"`
	Millis  int `asn1:"optional,tag:0"`
	Micros  int `asn1:"optional,tag:1"`
}

type tstInfo struct {
	Version   int
	Policy    asn1.ObjectIdentifier
	Imprint   messageImprint
	Serial    *big.Int
	GenTime   time.Time     `asn1:"generalized"`
	Accuracy  accuracy      `asn1:"optional"`
	Ordering  bool          `asn1:"optional,default:false"`
	Nonce     *big.Int      `asn1:"optional"`
	TSA       asn1.RawValue `asn1:"optional,tag:0"`
	Extension asn1.RawValue `asn1:"optional,tag:1"`
}

// ParseTimeStamp reads a timestamp token.
func ParseTimeStamp(token []byte) (*TimeStampInfo, error) {
	sd, err := ParseSignedData(token)
	if err != nil {
		return nil, msg.Errorf("PDX-SIGN-142", "time stamp: %w", err)
	}
	if !sd.ContentType.Equal(oidTSTInfo) {
		return nil, msg.New("PDX-SIGN-143", "time stamp: the content is not a TSTInfo")
	}
	var ti tstInfo
	if _, err := asn1.Unmarshal(sd.Content, &ti); err != nil {
		return nil, msg.Errorf("PDX-SIGN-144", "time stamp: TSTInfo not readable: %v", err)
	}
	return &TimeStampInfo{Time: ti.GenTime, Imprint: ti.Imprint.Hash, Hash: ti.Imprint.Alg.Algorithm,
		Nonce: ti.Nonce, Serial: ti.Serial, Certificates: sd.Certificates}, nil
}

// SignedDataInfo are the parts of a CMS SignedData that pdx needs.
type SignedDataInfo struct {
	ContentType  asn1.ObjectIdentifier
	Content      []byte
	Certificates []*x509.Certificate
	// SignerInfos are the DER encodings of the SignerInfo entries.
	SignerInfos [][]byte
}

type contentInfo struct {
	Type    asn1.ObjectIdentifier
	Content asn1.RawValue `asn1:"explicit,tag:0"`
}

type encapContentInfo struct {
	Type    asn1.ObjectIdentifier
	Content asn1.RawValue `asn1:"optional,explicit,tag:0"`
}

type signedData struct {
	Version     int
	DigestAlgs  asn1.RawValue
	Encap       encapContentInfo
	Certs       asn1.RawValue `asn1:"optional,tag:0"`
	CRLs        asn1.RawValue `asn1:"optional,tag:1"`
	SignerInfos asn1.RawValue
}

// ParseSignedData reads a CMS ContentInfo with SignedData (RFC 5652).
func ParseSignedData(der []byte) (*SignedDataInfo, error) {
	var ci contentInfo
	if _, err := asn1.Unmarshal(der, &ci); err != nil {
		return nil, msg.Errorf("PDX-SIGN-145", "CMS not readable: %v", err)
	}
	if !ci.Type.Equal(oidSignedData) {
		return nil, msg.New("PDX-SIGN-146", "CMS contains no SignedData")
	}
	var sd signedData
	if _, err := asn1.Unmarshal(ci.Content.Bytes, &sd); err != nil {
		return nil, msg.Errorf("PDX-SIGN-147", "SignedData not readable: %v", err)
	}
	out := &SignedDataInfo{ContentType: sd.Encap.Type}
	if len(sd.Encap.Content.Bytes) > 0 {
		var oct []byte
		if _, err := asn1.Unmarshal(sd.Encap.Content.Bytes, &oct); err != nil {
			return nil, msg.Errorf("PDX-SIGN-148", "content of SignedData not readable: %v", err)
		}
		out.Content = oct
	}
	if len(sd.Certs.Bytes) > 0 {
		certs, err := x509.ParseCertificates(sd.Certs.Bytes)
		if err != nil {
			return nil, msg.Errorf("PDX-SIGN-149", "certificates in SignedData: %v", err)
		}
		out.Certificates = certs
	}
	for rest := sd.SignerInfos.Bytes; len(rest) > 0; {
		var raw asn1.RawValue
		var err error
		if rest, err = asn1.Unmarshal(rest, &raw); err != nil {
			return nil, msg.Errorf("PDX-SIGN-150", "SignerInfo not readable: %v", err)
		}
		out.SignerInfos = append(out.SignerInfos, raw.FullBytes)
	}
	return out, nil
}
