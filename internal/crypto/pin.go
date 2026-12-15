package crypto

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math/big"

	"github.com/junaidmd0980/swoop/internal/protocol"
)

func GeneratePIN() (string, error) {
	num, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return "", err
	}

	return fmt.Sprintf("%06d", num.Int64()), nil
}

func GenerateToken() (string, error) {
	randBytes := make([]byte, 16)
	if _, err := rand.Read(randBytes); err != nil {
		return "", err
	}

	return hex.EncodeToString(randBytes), nil
}

func ManifestDigest(o protocol.TransferOffer) []byte {
	hasher := sha256.New()
	fmt.Fprintf(hasher, "v%d\n", o.Version)
	fmt.Fprintf(hasher, "s%d:%s\n", len(o.Sender), o.Sender)
	for _, f := range o.Files {
		fmt.Fprintf(hasher, "%d:%s|%d|%s\n", len(f.Path), f.Path, f.Size, f.SHA256)
	}
	return hasher.Sum(nil)
}

func ComputeProof(pin string, ekm []byte, offer protocol.TransferOffer) string {
	mac := hmac.New(sha256.New, []byte(pin))
	mac.Write(ekm)
	mac.Write(ManifestDigest(offer))
	return hex.EncodeToString(mac.Sum(nil))
}

func VerifyProof(pin string, ekm []byte, offer protocol.TransferOffer, proof string) bool {
	got, err := hex.DecodeString(proof)
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, []byte(pin))
	mac.Write(ekm)
	mac.Write(ManifestDigest(offer))
	return hmac.Equal(got, mac.Sum(nil))
}
