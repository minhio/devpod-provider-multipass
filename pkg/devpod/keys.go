package devpod

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"os"
	"path/filepath"

	"golang.org/x/crypto/ssh"
)

// Keep the key format and filenames used by existing DevPod machines.
const privateKeyName = "id_devpod_rsa"

func loadMachineKey(folder string) (ssh.Signer, error) {
	data, err := os.ReadFile(filepath.Join(folder, privateKeyName))
	if err != nil {
		return nil, err
	}
	return ssh.ParsePrivateKey(data)
}

func machinePublicKey(folder string) ([]byte, error) {
	signer, err := loadMachineKey(folder)
	if errors.Is(err, os.ErrNotExist) {
		signer, err = generateMachineKey(folder)
	}
	if err != nil {
		return nil, err
	}

	publicKey := ssh.MarshalAuthorizedKey(signer.PublicKey())
	if err := os.WriteFile(filepath.Join(folder, privateKeyName+".pub"), publicKey, 0644); err != nil {
		return nil, err
	}
	return publicKey, nil
}

func generateMachineKey(folder string) (ssh.Signer, error) {
	key, err := rsa.GenerateKey(rand.Reader, 3072)
	if err != nil {
		return nil, err
	}
	// Never overwrite an existing machine's private key.
	f, err := os.OpenFile(filepath.Join(folder, privateKeyName), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return nil, err
	}
	err = pem.Encode(f, &pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
	if err := errors.Join(err, f.Close()); err != nil {
		return nil, err
	}
	return ssh.NewSignerFromKey(key)
}
