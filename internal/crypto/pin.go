package crypto

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math/big"
	"strconv"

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

func ComputeProof(pin string, ekm []byte, offer protocol.TransferOffer) string {
	mac := hmac.New(sha256.New, []byte(pin))
	mac.Write(ekm)
	mac.Write([]byte(offer.Filename))
	mac.Write([]byte(strconv.FormatInt(offer.Size, 10)))
	mac.Write([]byte(offer.SHA256))
	return hex.EncodeToString(mac.Sum(nil))
}

func VerifyProof(pin string, ekm []byte, offer protocol.TransferOffer, expectedProof string) bool {
	actual := ComputeProof(pin, ekm, offer)
	return hmac.Equal([]byte(actual), []byte(expectedProof))
}
