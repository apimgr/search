package security

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPGPRotationStagesThenPromotesKeypair(t *testing.T) {
	configDir := t.TempDir()
	oldKeypair := generateTestKeypair(t)
	newKeypair := generateTestKeypair(t)
	if err := SavePublicKey(configDir, oldKeypair.PublicKeyArmor); err != nil {
		t.Fatal(err)
	}
	if err := SaveEncryptedPrivateKey(configDir, oldKeypair.EncryptedPrivateKey); err != nil {
		t.Fatal(err)
	}
	oldPrivate, err := UnlockPrivateKey(oldKeypair.EncryptedPrivateKey, "test-installation-secret")
	if err != nil {
		t.Fatal(err)
	}
	signature, err := SignDetached(oldPrivate, []byte(newKeypair.PublicKeyArmor))
	if err != nil {
		t.Fatal(err)
	}
	rotatedAt := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	if err := StagePGPRotation(configDir, newKeypair, signature, rotatedAt); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(configDir, PGPDirName)
	activePublic, err := os.ReadFile(filepath.Join(dir, PGPPublicKeyFilename))
	if err != nil {
		t.Fatal(err)
	}
	if string(activePublic) != oldKeypair.PublicKeyArmor {
		t.Fatal("staging replaced the active public key before the metadata commit")
	}
	if err := FinalizePGPRotation(configDir, newKeypair.Fingerprint); err != nil {
		t.Fatal(err)
	}
	activePublic, err = os.ReadFile(filepath.Join(dir, PGPPublicKeyFilename))
	if err != nil {
		t.Fatal(err)
	}
	if string(activePublic) != newKeypair.PublicKeyArmor {
		t.Fatal("active public key was not promoted")
	}
	activePrivate, err := os.ReadFile(filepath.Join(dir, PGPEncryptedPrivateKeyFilename))
	if err != nil {
		t.Fatal(err)
	}
	if string(activePrivate) != newKeypair.EncryptedPrivateKey {
		t.Fatal("active encrypted private key was not promoted")
	}
	oldPrivateBytes, err := os.ReadFile(filepath.Join(dir, PGPOldEncryptedPrivateKeyFilename))
	if err != nil {
		t.Fatal(err)
	}
	if string(oldPrivateBytes) != oldKeypair.EncryptedPrivateKey {
		t.Fatal("previous encrypted private key was not retained")
	}
	expiry, err := os.ReadFile(filepath.Join(dir, PGPOldKeyExpiryFilename))
	if err != nil {
		t.Fatal(err)
	}
	wantExpiry := rotatedAt.Add(PGPOldKeyGracePeriod).Format(time.RFC3339)
	if string(expiry) != wantExpiry {
		t.Fatalf("retired key expiry = %q, want %q", expiry, wantExpiry)
	}
	for _, name := range []string{PGPPublicKeyStagedFilename, PGPEncryptedPrivateKeyStagedFilename, PGPRotationSignatureStagedFilename, PGPOldKeyExpiryStagedFilename} {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Errorf("staged file %s remains after promotion: %v", name, err)
		}
	}
}

func TestPGPRotationReplacesPreviousRetiredKey(t *testing.T) {
	configDir := t.TempDir()
	oldKeypair := generateTestKeypair(t)
	newKeypair := generateTestKeypair(t)
	if err := SavePublicKey(configDir, oldKeypair.PublicKeyArmor); err != nil {
		t.Fatal(err)
	}
	if err := SaveEncryptedPrivateKey(configDir, oldKeypair.EncryptedPrivateKey); err != nil {
		t.Fatal(err)
	}
	previouslyRetired := filepath.Join(configDir, PGPDirName, PGPOldEncryptedPrivateKeyFilename)
	if err := os.WriteFile(previouslyRetired, []byte("earlier-retired-key"), 0o600); err != nil {
		t.Fatal(err)
	}
	rotatedAt := time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)
	if err := StagePGPRotation(configDir, newKeypair, "signature", rotatedAt); err != nil {
		t.Fatal(err)
	}
	if err := CheckPGPRotationFiles(configDir); err != nil {
		t.Fatalf("CheckPGPRotationFiles() refused a second rotation: %v", err)
	}
	if err := FinalizePGPRotation(configDir, newKeypair.Fingerprint); err != nil {
		t.Fatalf("FinalizePGPRotation() second rotation: %v", err)
	}
	activePrivate, err := os.ReadFile(filepath.Join(configDir, PGPDirName, PGPEncryptedPrivateKeyFilename))
	if err != nil {
		t.Fatal(err)
	}
	if string(activePrivate) != newKeypair.EncryptedPrivateKey {
		t.Fatal("new private key was not promoted")
	}
	retiredPrivate, err := os.ReadFile(previouslyRetired)
	if err != nil {
		t.Fatal(err)
	}
	if string(retiredPrivate) != oldKeypair.EncryptedPrivateKey {
		t.Fatal("retained key was not replaced by the key being retired")
	}
	if _, err := os.Stat(filepath.Join(configDir, PGPDirName, ".pgp.priv.old.asc.enc.replaced")); !os.IsNotExist(err) {
		t.Fatalf("superseded retained key staging file remains: %v", err)
	}
	expiry, err := os.ReadFile(filepath.Join(configDir, PGPDirName, PGPOldKeyExpiryFilename))
	if err != nil {
		t.Fatal(err)
	}
	if want := rotatedAt.Add(PGPOldKeyGracePeriod).Format(time.RFC3339); string(expiry) != want {
		t.Fatalf("retained key expiry = %q, want restarted 30-day expiry %q", expiry, want)
	}
}

func TestPGPRotationResumesAfterRetainedKeyWasStagedAside(t *testing.T) {
	configDir := t.TempDir()
	activeKeypair := generateTestKeypair(t)
	newKeypair := generateTestKeypair(t)
	if err := SavePublicKey(configDir, activeKeypair.PublicKeyArmor); err != nil {
		t.Fatal(err)
	}
	if err := SaveEncryptedPrivateKey(configDir, activeKeypair.EncryptedPrivateKey); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(configDir, PGPDirName)
	oldPath := filepath.Join(dir, PGPOldEncryptedPrivateKeyFilename)
	if err := os.WriteFile(oldPath, []byte("earlier-retired-key"), 0o600); err != nil {
		t.Fatal(err)
	}
	rotatedAt := time.Date(2026, 4, 5, 6, 7, 8, 0, time.UTC)
	if err := StagePGPRotation(configDir, newKeypair, "signature", rotatedAt); err != nil {
		t.Fatal(err)
	}
	backupPath := filepath.Join(dir, ".pgp.priv.old.asc.enc.replaced")
	if err := os.Rename(oldPath, backupPath); err != nil {
		t.Fatal(err)
	}
	if err := FinalizePGPRotation(configDir, newKeypair.Fingerprint); err != nil {
		t.Fatalf("FinalizePGPRotation() did not resume interrupted second rotation: %v", err)
	}
	retiredPrivate, err := os.ReadFile(oldPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(retiredPrivate) != activeKeypair.EncryptedPrivateKey {
		t.Fatal("recovered rotation did not retain the active key being retired")
	}
	if _, err := os.Stat(backupPath); !os.IsNotExist(err) {
		t.Fatalf("recovered rotation left the earlier retired key behind: %v", err)
	}
}
