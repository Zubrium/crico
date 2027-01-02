package coreconfig

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	d "github.com/Zubrium/crico/cli/domain/coreconfig"
	"os"
)

// InputsMAC binds a saved plan to its resolved inputs without storing secrets
// or an unkeyed digest that could be used to guess them offline.
func InputsMAC(keyFile, system string, resources []d.Resource) (string, error) {
	key, err := os.ReadFile(keyFile)
	if err != nil || len(key) == 0 {
		return "", errors.New("cannot read client key")
	}
	body, err := json.Marshal(struct {
		System    string       `json:"system"`
		Resources []d.Resource `json:"resources"`
	}{system, resources})
	if err != nil {
		return "", errors.New("invalid plan inputs")
	}
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte("crico-plan-inputs-v1\x00"))
	mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil)), nil
}
