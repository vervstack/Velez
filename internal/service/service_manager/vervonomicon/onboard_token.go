package vervonomicon

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"sync"

	"go.redsock.ru/rerrors"
	"google.golang.org/protobuf/proto"

	pb "go.vervstack.ru/Velez/internal/api/server/velez_api"
)

var (
	onboardTokenOnce       sync.Once
	onboardTokenKey        [32]byte
	errOnboardTokenKey     error
	errInvalidOnboardToken = rerrors.New("onboarding preview is invalid or expired")
)

type OnboardSnapshot struct {
	Base    map[string][]byte         `json:"base"`
	Target  map[string][]byte         `json:"target"`
	Request []byte                    `json:"request"`
	Blocks  []*pb.OnboardPreviewBlock `json:"blocks"`
}

func OnboardRequestBytes(req *pb.RegisterContainer_Request) ([]byte, error) {
	clone := proto.CloneOf(req)

	clone.PreviewToken = ""

	options := proto.MarshalOptions{Deterministic: true}

	raw, err := options.Marshal(clone)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return raw, nil
}

func onboardTokenCipher() (cipher.AEAD, error) {
	onboardTokenOnce.Do(func() { _, errOnboardTokenKey = rand.Read(onboardTokenKey[:]) })

	if errOnboardTokenKey != nil {
		return nil, rerrors.Wrap(errOnboardTokenKey)
	}

	block, err := aes.NewCipher(onboardTokenKey[:])
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	result, err := cipher.NewGCM(block)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return result, nil
}

func SealOnboardSnapshot(snapshot OnboardSnapshot) (string, error) {
	raw, err := json.Marshal(snapshot)
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	crypt, err := onboardTokenCipher()
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	nonce := make([]byte, crypt.NonceSize())

	_, err = rand.Read(nonce)
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	sealed := crypt.Seal(nonce, nonce, raw, nil)

	return base64.RawURLEncoding.EncodeToString(sealed), nil
}

func OpenOnboardSnapshot(token string) (OnboardSnapshot, error) {
	var snapshot OnboardSnapshot

	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return snapshot, rerrors.Wrap(errInvalidOnboardToken)
	}

	crypt, err := onboardTokenCipher()
	if err != nil {
		return snapshot, rerrors.Wrap(err)
	}

	if len(raw) < crypt.NonceSize() {
		return snapshot, rerrors.Wrap(errInvalidOnboardToken)
	}

	nonce := raw[:crypt.NonceSize()]

	raw, err = crypt.Open(nil, nonce, raw[crypt.NonceSize():], nil)
	if err != nil {
		return snapshot, rerrors.Wrap(errInvalidOnboardToken)
	}

	err = json.Unmarshal(raw, &snapshot)
	if err != nil {
		return snapshot, rerrors.Wrap(errInvalidOnboardToken)
	}

	return snapshot, nil
}
